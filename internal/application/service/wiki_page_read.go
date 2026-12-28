package service

import (
	"context"

	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/types"
)

func (s *wikiPageService) FilterReadablePage(ctx context.Context, kbID string, page *types.WikiPage) (*types.WikiPage, error) {
	if page == nil {
		return nil, nil
	}
	if page.KnowledgeBaseID != kbID {
		return nil, repository.ErrWikiPageNotFound
	}
	pages, err := s.filterReadablePages(ctx, []*types.WikiPage{page})
	if err != nil {
		return nil, err
	}
	return pages[0], nil
}

func (s *wikiPageService) filterReadablePages(ctx context.Context, pages []*types.WikiPage) ([]*types.WikiPage, error) {
	result := make([]*types.WikiPage, 0, len(pages))
	checked := make(map[string]bool)
	for _, page := range pages {
		if page == nil {
			continue
		}
		kbID := page.KnowledgeBaseID
		if !checked[kbID] {
			if err := types.AuthorizeAPIKeyKnowledgeBases(ctx, kbID); err != nil {
				return nil, err
			}
			if s.kbService != nil {
				kb, err := s.kbService.GetKnowledgeBaseByIDOnly(ctx, kbID)
				if err != nil {
					return nil, err
				}
				if _, err := access.ResolveKB(ctx, kb, types.KBRead); err != nil {
					return nil, err
				}
			}
			checked[kbID] = true
		}
		copyPage := *page
		copyPage.SourceRefs = append(types.StringArray(nil), page.SourceRefs...)
		copyPage.ChunkRefs = append(types.StringArray(nil), page.ChunkRefs...)
		copyPage.Contributions = nil
		stripWikiPageInlineChunkCitations(&copyPage)
		result = append(result, &copyPage)
	}
	if err := s.repo.FilterReadablePages(ctx, result); err != nil {
		return nil, err
	}
	return result, nil
}
