package service

import (
	"context"
	"sort"
	"strings"

	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/types"
)

func wikiUseContributions(page *types.WikiPage) bool {
	return wikiUseContributionsWithBytes(page, 0)
}

func wikiUseContributionsWithBytes(page *types.WikiPage, addedBytes int) bool {
	if page == nil {
		return false
	}
	if page.ContributionVersion > 0 || len(page.Content)+addedBytes >= wikiPositiveSetting("WEKBGO_WIKI_HUB_MAX_BYTES", 65536) {
		return true
	}
	unique := map[string]bool{}
	for _, ref := range page.SourceRefs {
		if id, _ := types.ParseWikiSourceRef(ref); id != "" {
			unique[id] = true
		}
	}
	return len(unique) >= wikiPositiveSetting("WEKBGO_WIKI_HUB_MAX_SOURCES", 32)
}

func wikiRemoveContribution(ctx context.Context, id string) context.Context {
	return repository.WithWikiContributions(ctx, []types.WikiPageContribution{{KnowledgeID: id}})
}
func (s *wikiIngestService) wikiContributionRows(ctx context.Context, add []SlugUpdate) ([]types.WikiPageContribution, error) {
	chunkContentByID := s.resolveCitedChunks(ctx, add)
	bySource := make(map[string]types.WikiPageContribution, len(add))
	for _, u := range add {
		content := strings.TrimSpace(u.Item.Description + "\n\n" + u.Item.Details)
		if content == "" {
			content = strings.TrimSpace(u.DocSummary)
		}
		if content == "" && len(u.SourceChunks) > 0 {
			content = collectCitedChunkContent(u.SourceChunks, chunkContentByID)
		}
		c := types.WikiPageContribution{KnowledgeID: u.KnowledgeID, Title: u.DocTitle, Content: content, ChunkRefs: append(types.StringArray(nil), u.SourceChunks...)}
		if q := wikiReq(ctx); q != nil {
			if w := q.run.docs[u.KnowledgeID]; w != nil {
				c.SourceRevision = w.plan.SourceRevision
			}
		}
		bySource[c.KnowledgeID] = c
	}
	rows := make([]types.WikiPageContribution, 0, len(bySource))
	for _, c := range bySource {
		rows = append(rows, c)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].KnowledgeID < rows[j].KnowledgeID })
	return rows, nil
}

func wikiContributionBytes(rows []types.WikiPageContribution) int {
	total := 0
	for _, row := range rows {
		total += len(row.Content)
	}
	return total
}

func (s *wikiIngestService) wikiWriteContributions(ctx context.Context, page *types.WikiPage, remove, add []SlugUpdate, additions []types.WikiPageContribution, kind string, exists bool) (bool, string, bool, bool, error) {
	bySource := map[string]types.WikiPageContribution{}
	for _, u := range remove {
		if u.KnowledgeID != "" {
			bySource[u.KnowledgeID] = types.WikiPageContribution{KnowledgeID: u.KnowledgeID}
		}
	}
	for _, c := range additions {
		if c.KnowledgeID == "" || c.Content == "" {
			return false, kind, true, false, errWikiContributionContentMissing
		}
		bySource[c.KnowledgeID] = c
	}
	if len(bySource) == 0 {
		return false, kind, true, false, errWikiContributionContentMissing
	}
	rows := make([]types.WikiPageContribution, 0, len(bySource))
	for _, c := range bySource {
		rows = append(rows, c)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].KnowledgeID < rows[j].KnowledgeID })
	if err := s.checkWikiPageRetrySources(ctx, page.KnowledgeBaseID, add); err != nil {
		return false, kind, true, false, err
	}
	removed := make(map[string]struct{}, len(remove))
	for _, update := range remove {
		if update.KnowledgeID != "" {
			removed[update.KnowledgeID] = struct{}{}
		}
	}
	titles := make(map[string]string, len(page.SourceRefs)+len(additions))
	for _, ref := range page.SourceRefs {
		id, title := types.ParseWikiSourceRef(ref)
		if id == "" {
			continue
		}
		if _, drop := removed[id]; !drop {
			titles[id] = title
		}
	}
	for _, update := range add {
		titles[update.KnowledgeID] = update.DocTitle
	}
	ids := make([]string, 0, len(titles))
	for id := range titles {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	page.SourceRefs = make(types.StringArray, 0, len(ids))
	for _, id := range ids {
		page.SourceRefs = append(page.SourceRefs, types.FormatWikiSourceRef(id, titles[id]))
	}
	err := s.wikiService.WritePageContributions(ctx, page, rows, exists)
	return err == nil, kind, err != nil, false, err
}
