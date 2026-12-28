package repository

import (
	"context"
	"strings"

	"github.com/somnifex/wekbgo/internal/types"
)

// FilterReadablePages only mutates response copies supplied by the service.
func (r *wikiPageRepository) FilterReadablePages(ctx context.Context, pages []*types.WikiPage) error {
	byKB := make(map[string][]*types.WikiPage)
	for _, page := range pages {
		if page != nil {
			byKB[page.KnowledgeBaseID] = append(byKB[page.KnowledgeBaseID], page)
		}
	}
	for kb, group := range byKB {
		if err := types.AuthorizeAPIKeyKnowledgeBases(ctx, kb); err != nil {
			return err
		}
		ids, pageIDs, chunkIDs := []string{}, []string{}, []string{}
		for _, page := range group {
			ids = append(ids, page.SourceKnowledgeIDs()...)
			pageIDs = append(pageIDs, page.ID)
			chunkIDs = append(chunkIDs, page.ChunkRefs...)
		}
		docs := make(map[string]types.Knowledge)
		const batch = 500
		for start := 0; start < len(ids); start += batch {
			var rows []types.Knowledge
			if err := r.db.WithContext(ctx).Select("id, title, file_name").Where(
				"knowledge_base_id=? AND id IN ? AND NOT version_stage AND enable_status='enabled'", kb, ids[start:min(start+batch, len(ids))]).Find(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				docs[row.ID] = row
			}
		}
		contributions := make(map[string][]types.WikiPageContribution)
		for start := 0; start < len(pageIDs); start += batch {
			var rows []types.WikiPageContribution
			if err := r.db.WithContext(ctx).Where("knowledge_base_id=? AND page_id IN ?", kb, pageIDs[start:min(start+batch, len(pageIDs))]).Order("knowledge_id").Find(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				contributions[row.PageID] = append(contributions[row.PageID], row)
			}
		}
		owners := make(map[string]string)
		for start := 0; start < len(chunkIDs); start += batch {
			var rows []types.Chunk
			if err := r.db.WithContext(ctx).Select("id, knowledge_id").Where("knowledge_base_id=? AND id IN ? AND is_enabled", kb, chunkIDs[start:min(start+batch, len(chunkIDs))]).Find(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				owners[row.ID] = row.KnowledgeID
			}
		}
		for _, page := range group {
			refs := make(types.StringArray, 0, len(page.SourceRefs))
			allowed := make(map[string]bool)
			for _, ref := range page.SourceRefs {
				id := types.WikiSourceKnowledgeID(ref)
				doc, valid := docs[id]
				if !valid || allowed[id] {
					continue
				}
				allowed[id] = true
				title := strings.TrimSpace(doc.Title)
				if title == "" {
					title = doc.FileName
				}
				refs = append(refs, types.FormatWikiSourceRef(id, title))
			}
			page.SourceRefs = refs
			page.Contributions = nil
			covered := make(map[string]bool)
			for _, row := range contributions[page.ID] {
				covered[row.KnowledgeID] = true
				if allowed[row.KnowledgeID] && row.Content != "" {
					doc := docs[row.KnowledgeID]
					row.Title = strings.TrimSpace(doc.Title)
					if row.Title == "" {
						row.Title = doc.FileName
					}
					page.Contributions = append(page.Contributions, row)
				}
			}
			chunks := make(types.StringArray, 0, len(page.ChunkRefs))
			seen := make(map[string]bool)
			appendRef := func(ref string) {
				if ref != "" && !seen[ref] {
					seen[ref] = true
					chunks = append(chunks, ref)
				}
			}
			for _, ref := range page.ChunkRefs {
				id := owners[ref]
				if allowed[id] && !covered[id] {
					appendRef(ref)
				}
			}
			for _, row := range page.Contributions {
				for _, ref := range row.ChunkRefs {
					appendRef(ref)
				}
			}
			page.ChunkRefs = chunks
		}
	}
	return nil
}
