package service

import (
	"context"
	"errors"

	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var errWikiAutoGenerationDisabled = errors.New("wiki automatic generation disabled")

type wikiManualCleanupKey struct{}

func wikiManualPage(page *types.WikiPage) bool {
	return page != nil && !wikiUseContributions(page) &&
		(page.LastEditSource == types.WikiEditSourceUser || page.LastEditSource == types.WikiEditSourceRevert)
}

func checkWikiAutomaticGeneration(tx *gorm.DB, kbID string) error {
	var kb types.KnowledgeBase
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id=?", kbID).Take(&kb).Error; err != nil {
		return err
	}
	if !kb.IsWikiAutoGenerateEnabled() {
		return errWikiAutoGenerationDisabled
	}
	return nil
}

func (s *wikiIngestService) cleanManualWikiRetracts(ctx context.Context, page *types.WikiPage, retracts []SlugUpdate) (bool, string, bool, bool, error) {
	removed := make(map[string]bool, len(retracts))
	chunkIDs := make(map[string]bool)
	for _, update := range retracts {
		removed[update.KnowledgeID] = true
		if s.chunkRepo == nil {
			continue
		}
		chunks, err := s.chunkRepo.ListAllChunksByKnowledgeID(ctx, update.KnowledgeID)
		if err != nil {
			return false, "retract", false, false, err
		}
		for _, chunk := range chunks {
			if chunk != nil && chunk.KnowledgeBaseID == page.KnowledgeBaseID {
				chunkIDs[chunk.ID] = true
			}
		}
	}
	refs := make(types.StringArray, 0, len(page.SourceRefs))
	for _, ref := range page.SourceRefs {
		if !removed[types.WikiSourceKnowledgeID(ref)] {
			refs = append(refs, ref)
		}
	}
	page.SourceRefs = refs
	page.ChunkRefs = removeChunkRefs(page.ChunkRefs, chunkIDs)
	err := s.wikiService.UpdatePageMeta(context.WithValue(ctx, wikiManualCleanupKey{}, true), page)
	return err == nil, "retract", false, false, err
}
