package service

import (
	"context"

	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
)

// fetchKnowledgeData gets knowledge data in batch.
func (s *knowledgeBaseService) fetchKnowledgeData(ctx context.Context,

	knowledgeIDs []string,
) (map[string]*types.Knowledge, error) {
	knowledges, err := s.kgRepo.GetKnowledgeBatch(ctx, knowledgeIDs)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{

			"knowledge_ids": knowledgeIDs,
		})
		return nil, err
	}

	knowledgeMap := make(map[string]*types.Knowledge, len(knowledges))
	for _, knowledge := range knowledges {
		knowledgeMap[knowledge.ID] = knowledge
	}

	return knowledgeMap, nil
}

func (s *knowledgeBaseService) fetchKnowledgeDataAuthorized(ctx context.Context,

	knowledgeIDs []string,
) (map[string]*types.Knowledge, error) {
	rows, err := s.fetchKnowledgeData(ctx, knowledgeIDs)
	if err != nil {
		return nil, err
	}
	permissions := kbReadPermissions(ctx)
	knowledgeMap := make(map[string]*types.Knowledge, len(rows))
	appendAllowed := func(k *types.Knowledge) {
		if k == nil {
			return
		}
		allowed, err := permissions.Check(k.KnowledgeBaseID, types.KBRead)
		if err == nil && allowed {
			knowledgeMap[k.ID] = k
		}
	}
	for _, k := range rows {
		appendAllowed(k)
	}
	return knowledgeMap, nil
}

func (s *knowledgeBaseService) listChunksByIDAuthorized(ctx context.Context,

	chunkIDs []string,
) ([]*types.Chunk, error) {
	rows, err := s.chunkRepo.ListChunksByID(ctx, chunkIDs)
	if err != nil {
		return nil, err
	}
	permissions := kbReadPermissions(ctx)
	chunks := make([]*types.Chunk, 0, len(rows))
	foundSet := make(map[string]bool)
	appendAllowed := func(c *types.Chunk) {
		if c == nil || foundSet[c.ID] {
			return
		}
		allowed, err := permissions.Check(c.KnowledgeBaseID, types.KBRead)
		if err == nil && allowed {
			chunks = append(chunks, c)
			foundSet[c.ID] = true
		}
	}
	for _, c := range rows {
		appendAllowed(c)
	}
	return chunks, nil
}
