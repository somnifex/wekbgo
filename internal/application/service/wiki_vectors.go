package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"math"
	"slices"
	"strings"
)

func wikiUnits(page types.WikiPage) []string {
	units := []string{page.Title + " " + strings.Join(page.Aliases, " "), page.Summary}
	for _, section := range strings.Split(page.Content, "\n#") {
		r := []rune(strings.TrimSpace(section))
		for len(r) > 0 && len(units) < 32 {
			n := min(900, len(r))
			units = append(units, string(r[:n]))
			r = r[n:]
		}
	}
	return slices.DeleteFunc(units, func(v string) bool { return strings.TrimSpace(v) == "" })
}
func cosineMatch(a, b []float32) float64 {
	if len(a) != len(b) {
		return 0
	}
	var dot, aa, bb float64
	for i, x := range a {
		y := b[i]
		dot += float64(x) * float64(y)
		aa += float64(x) * float64(x)
		bb += float64(y) * float64(y)
	}
	if aa == 0 || bb == 0 {
		return 0
	}
	return dot / math.Sqrt(aa*bb)
}

// The online ranker only embeds the question. Page embeddings are published by a build.
type wikiRanker struct {
	query            []float32
	model            string
	matched, missing int
}

func (s *knowledgeBaseService) wikiRanker(ctx context.Context, r retrievalScope, query string) *wikiRanker {
	rank := &wikiRanker{}
	if r.kb.EmbeddingModelID == "" {
		return rank
	}
	model, err := s.modelService.GetEmbeddingModel(ctx, r.kb.EmbeddingModelID)
	if err != nil || model == nil {
		return rank
	}
	vec, err := s.GetQueryEmbedding(ctx, r.kb.ID, query)
	if err == nil {
		rank.query = vec
		rank.model = model.GetModelName()
	}
	return rank
}
func wikiVectorKey(kb *types.KnowledgeBase, c *wikiCandidate, units []string, model string, dimension int) string {
	body, _ := json.Marshal([]any{kb.ID, c.page.ID, c.page.Version, c.page.ContributionVersion, c.page.SourceRefs, c.page.ChunkRefs, c.revisions, units, kb.EmbeddingModelID, model, dimension})
	return fmt.Sprintf("%x", sha256.Sum256(body))
}
func (rank *wikiRanker) status() string {
	if rank.matched == 0 {
		return "text_only"
	}
	if rank.missing > 0 {
		return "partial"
	}
	return "ok"
}
func (rank *wikiRanker) score(db *gorm.DB, kb *types.KnowledgeBase, pages []*wikiCandidate) error {
	if len(rank.query) == 0 || len(pages) == 0 {
		return nil
	}
	keys := make([]string, len(pages))
	units := make([][]string, len(pages))
	for i, c := range pages {
		units[i] = wikiUnits(c.page)
		keys[i] = wikiVectorKey(kb, c, units[i], rank.model, len(rank.query))
	}
	var rows []struct{ Fingerprint, PageID, Vectors string }
	if err := db.Table("wiki_retrieval_vectors").Select("fingerprint,page_id,vectors").Where("kb=? AND fingerprint IN ?", kb.ID, keys).Scan(&rows).Error; err != nil {
		return err
	}
	cached := map[string]string{}
	for _, row := range rows {
		cached[row.PageID] = row.Vectors
	}
	for i, c := range pages {
		var vectors [][]float32
		if json.Unmarshal([]byte(cached[c.page.ID]), &vectors) != nil || len(vectors) != len(units[i]) || slices.ContainsFunc(vectors, func(v []float32) bool { return len(v) != len(rank.query) }) {
			rank.missing++
			continue
		}
		rank.matched++
		best := 0.0
		for j, v := range vectors {
			score := cosineMatch(rank.query, v)
			if score > best && score >= 0.45 {
				best = score
				if c.score == 0 {
					c.hit.Snippet = units[i][j]
				}
			}
		}
		c.score += best * 3
	}
	return nil
}
