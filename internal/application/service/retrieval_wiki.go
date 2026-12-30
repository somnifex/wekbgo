package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"maps"
	"slices"
	"sort"
	"strings"
)

type wikiCandidate struct {
	page      types.WikiPage
	revisions map[string]string
	hit       types.WikiHit
	score     float64
	evidence  map[string]types.UnifiedHit
}

func wikiScore(p types.WikiPage, query string) (float64, string, string) {
	q := strings.ToLower(query)
	weight := 0.0
	for _, name := range append([]string{p.Title, p.Slug}, p.Aliases...) {
		n := strings.ToLower(strings.TrimSpace(name))
		if n == "" {
			continue
		}
		switch {
		case n == q:
			weight = 8
		case strings.Contains(n, q) || strings.Contains(q, n):
			weight = max(weight, 5)
		}
	}
	section, snippet := "", p.Summary
	if strings.Contains(strings.ToLower(p.Summary), q) {
		weight += 2
	}
	heading := ""
	for _, line := range strings.Split(p.Content, "\n") {
		if strings.HasPrefix(line, "#") {
			heading = strings.TrimSpace(strings.TrimLeft(line, "#"))
		}
		if strings.Contains(strings.ToLower(line), q) {
			section = heading
			snippet = line
			weight++
			break
		}
	}
	if snippet == "" {
		snippet = p.Content
	}
	r := []rune(snippet)
	return weight, section, string(r[:min(600, len(r))])
}

// Apply the document scope before loading any evidence or scoring a page.
func (r retrievalScope) pageInScope(p types.WikiPage) bool {
	docs := p.SourceKnowledgeIDs()
	if p.Status != "published" || p.KnowledgeBaseID != r.kb.ID || len(p.ChunkRefs) > 512 || len(docs) > 512 {
		return false
	}
	if len(docs) != len(p.SourceRefs) {
		return false
	}
	if len(docs) == 0 && (len(r.documents) > 0 || len(p.SourceRefs) > 0 || len(p.ChunkRefs) > 0 || p.LastEditSource != "user") {
		return false
	}
	for _, d := range docs {
		if len(r.documents) > 0 && !slices.Contains(r.documents, d) {
			return false
		}
	}
	return true
}
func (r retrievalScope) visiblePage(db *gorm.DB, p types.WikiPage) (*wikiCandidate, error) {
	pages, err := r.visiblePages(db, []types.WikiPage{p})
	if err != nil || len(pages) == 0 {
		return nil, err
	}
	return pages[0], nil
}

// Resolve all references for one bounded batch, not one round trip per page.
func (r retrievalScope) visiblePages(db *gorm.DB, pages []types.WikiPage) ([]*wikiCandidate, error) {
	var ids, docs, chunks []string
	for _, p := range pages {
		if r.pageInScope(p) {
			ids = append(ids, p.ID)
			docs = append(docs, p.SourceKnowledgeIDs()...)
			chunks = append(chunks, p.ChunkRefs...)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	var stale []string
	if err := db.Table("association_dependencies").Distinct("page_id").Where("kb=? AND page_id IN ? AND stale", r.kb.ID, ids).Pluck("page_id", &stale).Error; err != nil {
		return nil, err
	}
	var sources []wikiDocumentCandidate
	slices.Sort(docs)
	for batch := range slices.Chunk(slices.Compact(docs), 500) {
		var rows []wikiDocumentCandidate
		if err := db.Model(&types.Knowledge{}).Select("id,knowledge_base_id,file_hash,file_path").Where("knowledge_base_id=? AND id IN ? AND NOT version_stage AND enable_status='enabled' AND parse_status NOT IN ('deleting','cancelled')", r.kb.ID, batch).Find(&rows).Error; err != nil {
			return nil, err
		}
		sources = append(sources, rows...)
	}
	revisions, err := (&DocumentProgressService{db: db}).wikiDocumentRevisions(db.Statement.Context, sources)
	if err != nil {
		return nil, err
	}
	var contributions []types.WikiPageContribution
	if err := db.Model(&types.WikiPageContribution{}).Select("page_id,knowledge_id,source_revision").Where("knowledge_base_id=? AND page_id IN ?", r.kb.ID, ids).Find(&contributions).Error; err != nil {
		return nil, err
	}
	byPage := map[string][]types.WikiPageContribution{}
	for _, c := range contributions {
		byPage[c.PageID] = append(byPage[c.PageID], c)
	}
	evidence := map[string]types.UnifiedHit{}
	slices.Sort(chunks)
	for batch := range slices.Chunk(slices.Compact(chunks), 500) {
		rows, e := r.chunks(db, batch)
		if e != nil {
			return nil, e
		}
		maps.Copy(evidence, rows)
	}
	var out []*wikiCandidate
pageLoop:
	for _, p := range pages {
		if !r.pageInScope(p) || slices.Contains(stale, p.ID) {
			continue
		}
		docs := p.SourceKnowledgeIDs()
		var rev map[string]string
		if len(docs) > 0 {
			rev = map[string]string{}
		}
		for _, id := range docs {
			if revisions[id] == "" {
				continue pageLoop
			}
			rev[id] = revisions[id]
		}
		for _, c := range byPage[p.ID] {
			if c.SourceRevision == "" || rev[c.KnowledgeID] != c.SourceRevision {
				continue pageLoop
			}
		}
		hits := map[string]types.UnifiedHit{}
		for _, id := range p.ChunkRefs {
			h, ok := evidence[id]
			if !ok || rev[h.Doc] == "" {
				continue pageLoop
			}
			hits[id] = h
		}
		data, _ := json.Marshal([]any{p.ID, p.Version, p.ContributionVersion, p.Title, p.Aliases, p.Summary, p.Content, p.SourceRefs, p.ChunkRefs, p.InLinks, p.OutLinks, rev})
		out = append(out, &wikiCandidate{page: p, revisions: rev, hit: types.WikiHit{Fingerprint: fmt.Sprintf("%x", sha256.Sum256(data)), KB: r.kb.ID, ID: p.ID, Title: p.Title, Version: p.Version, Chunks: p.ChunkRefs}, evidence: hits})
	}
	return out, nil
}
func (s *knowledgeBaseService) wikiRecall(ctx context.Context, r retrievalScope, q types.UnifiedQuery, out *types.UnifiedResult) ([]types.UnifiedHit, string, error) {
	if !r.kb.IsWikiEnabled() {
		return nil, "unavailable", nil
	}
	db := s.db.WithContext(ctx)
	rank := s.wikiRanker(ctx, r, q.Query)
	var candidates []*wikiCandidate
	limit := min(q.Wiki.SeedLimit, q.TopK)
	// Keyset pagination keeps memory bounded. Only discard candidates after scoring.
	for after := ""; ; {
		var pages []types.WikiPage
		if err := db.Where("knowledge_base_id=? AND status='published' AND id>?", r.kb.ID, after).Order("id").Limit(64).Find(&pages).Error; err != nil {
			return nil, "", err
		}
		if len(pages) == 0 {
			break
		}
		after = pages[len(pages)-1].ID
		batch, err := r.visiblePages(db, pages)
		if err != nil {
			return nil, "", err
		}
		for _, c := range batch {
			c.score, c.hit.Section, c.hit.Snippet = wikiScore(c.page, q.Query)
		}
		if err := rank.score(db, r.kb, batch); err != nil {
			return nil, "", err
		}
		for _, c := range batch {
			if c.score > 0 {
				candidates = append(candidates, c)
			}
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			a, b := candidates[i], candidates[j]
			exactA, exactB := strings.EqualFold(a.page.Title, q.Query), strings.EqualFold(b.page.Title, q.Query)
			if exactA != exactB {
				return exactA
			}
			return a.score > b.score
		})
		if len(candidates) > limit {
			candidates = slices.Delete(candidates, limit, len(candidates))
		}
		if len(pages) < 64 {
			break
		}
	}
	status := rank.status()
	visited := map[string]bool{}
	for _, c := range candidates {
		visited[c.page.ID] = true
	}
	var hits []types.UnifiedHit
	for i := 0; i < len(candidates); i++ {
		c := candidates[i]
		if len(c.hit.Chunks) == 0 && len(c.page.SourceRefs) > 0 {
			var ids []string
			if err := r.current(db).Where("c.knowledge_id IN ?", c.page.SourceKnowledgeIDs()).Order("c.id").Limit(32).Pluck("c.id", &ids).Error; err != nil {
				return nil, "", err
			}
			rows, err := r.chunks(db, ids)
			if err != nil {
				return nil, "", err
			}
			// Backlinks are navigation aids. Only matching original paragraphs count as evidence.
			for _, id := range ids {
				h := rows[id]
				if h.ID != "" && (strings.Contains(strings.ToLower(h.Content), strings.ToLower(q.Query)) || c.page.Title != "" && strings.Contains(h.Content, c.page.Title)) {
					c.hit.Chunks = append(c.hit.Chunks, id)
					c.evidence[id] = h
					if len(c.hit.Chunks) == 3 {
						break
					}
				}
			}
		}
		out.Pages = append(out.Pages, c.hit)
		for _, id := range c.hit.Chunks {
			hits = append(hits, c.evidence[id])
		}
		if c.hit.Depth >= *q.Wiki.MaxDepth {
			continue
		}
		n := 0
		for _, slug := range append(slices.Clone(c.page.OutLinks), c.page.InLinks...) {
			var links []types.WikiPage
			if err := db.Where("knowledge_base_id=? AND status='published' AND slug=?", r.kb.ID, slug).Limit(1).Find(&links).Error; err != nil {
				return nil, "", err
			}
			if len(links) == 0 || visited[links[0].ID] {
				continue
			}
			next, err := r.visiblePage(db, links[0])
			if err != nil {
				return nil, "", err
			}
			if next != nil {
				_, next.hit.Section, next.hit.Snippet = wikiScore(next.page, q.Query)
			}
			if next == nil || visited[next.page.ID] {
				continue
			}
			if n >= 3 || len(candidates) >= q.TopK {
				out.Truncated = true
				break
			}
			visited[next.page.ID] = true
			next.hit.Depth = c.hit.Depth + 1
			candidates = append(candidates, next)
			n++
		}
	}
	return hits, status, nil
}
