package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/application/service/retriever"
	"github.com/somnifex/wekbgo/internal/models/embedding"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Stage vectors under fresh chunk IDs. Existing entries remain readable until
// their replacements and the list of retired IDs commit in one transaction.
func (s *knowledgeService) commitFAQBatch(ctx context.Context, kb *types.KnowledgeBase, doc *types.Knowledge, model embedding.Embedder, added, removed []*types.Chunk, replacementID string, recheck func(*gorm.DB) error) (err error) {
	if len(removed) > 0 && replacementID == "" {
		return access.ErrForbidden
	}
	engine, err := retriever.CreateRetrieveEngineForKB(ctx, s.retrieveEngine, s.ownership, kb.VectorStoreID)
	if err != nil {
		return err
	}
	var delta int64
	staged := make([]string, 0, len(added))
	committed := false
	defer func() {
		if committed || len(staged) == 0 {
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		// An interrupted commit may have succeeded. Never purge IDs now present in the DB.
		var live int64
		if e := s.db.WithContext(cleanup).Model(&types.Chunk{}).Where("id IN ?", staged).Count(&live).Error; e != nil || live > 0 {
			return
		}
		if e := engine.DeleteByChunkIDList(cleanup, staged, model.GetDimensions(), types.KnowledgeTypeFAQ); e != nil {
			err = errors.Join(err, fmt.Errorf("discard staged FAQ vectors: %w", e))
		}
	}()
	for _, batch := range []struct {
		rows   []*types.Chunk
		insert bool
	}{{removed, false}, {added, true}} {
		for i := 0; i < len(batch.rows); i += faqImportBatchSize {
			if err := recheck(s.db); err != nil {
				return err
			}
			rows := batch.rows[i:min(i+faqImportBatchSize, len(batch.rows))]
			var info []*types.IndexInfo
			for _, row := range rows {
				if row.ID == "" || row.KnowledgeID != doc.ID || row.KnowledgeBaseID != kb.ID {
					return access.ErrForbidden
				}
				items, e := s.buildFAQIndexInfoList(ctx, kb, row)
				if e != nil {
					return e
				}
				info = append(info, items...)
				if batch.insert {
					row.Status = int(types.ChunkStatusIndexed)
					staged = append(staged, row.ID)
				}
			}
			size := engine.EstimateStorageSize(ctx, model, info)
			if !batch.insert {
				delta -= size
				continue
			}
			if err := engine.BatchIndex(ctx, model, info); err != nil {
				return fmt.Errorf("stage FAQ index: %w", err)
			}
			delta += size
		}
	}
	if err := s.swapFAQChunks(ctx, doc, added, removed, replacementID, delta, recheck); err != nil {
		return err
	}
	committed = true
	doc.StorageSize = max(int64(0), doc.StorageSize+delta)
	if replacementID != "" {
		_, err = s.finishFAQReplacement(ctx, kb, doc, model, replacementID, recheck)
	}
	return err
}

func (s *knowledgeService) swapFAQChunks(ctx context.Context, doc *types.Knowledge, added, removed []*types.Chunk, taskID string, delta int64, recheck func(*gorm.DB) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current types.Knowledge
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id,storage_size,updated_at").Where("id=? AND knowledge_base_id=? AND type=?", doc.ID, doc.KnowledgeBaseID, types.KnowledgeTypeFAQ).Take(&current).Error; err != nil {
			return err
		}
		if !current.UpdatedAt.Equal(doc.UpdatedAt) {
			return errors.New("FAQ changed during import")
		}
		if err := recheck(tx); err != nil {
			return err
		}
		obsolete := make([]string, 0, len(removed))
		for _, chunk := range removed {
			obsolete = append(obsolete, chunk.ID)
		}
		if taskID != "" {
			ids, err := json.Marshal(obsolete)
			if err != nil {
				return err
			}
			res := tx.Table("task_scopes").Where("id=? AND source_id=? AND kind=? AND faq_cleanup IS NULL", taskID, doc.KnowledgeBaseID, types.TypeFAQImport).Update("faq_cleanup", string(ids))
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return errors.New("FAQ replacement already committed")
			}
		}
		for start := 0; start < len(obsolete); start += 500 {
			ids := obsolete[start:min(start+500, len(obsolete))]
			res := tx.Where("knowledge_base_id=? AND knowledge_id=? AND chunk_type=? AND id IN ?", doc.KnowledgeBaseID, doc.ID, types.ChunkTypeFAQ, ids).Delete(&types.Chunk{})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != int64(len(ids)) {
				return errors.New("FAQ entries changed during replacement")
			}
		}
		if err := repository.NewChunkRepository(tx).CreateChunks(ctx, added); err != nil {
			return err
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		if err := tx.Model(&current).Updates(map[string]any{"storage_size": max(int64(0), current.StorageSize+delta), "updated_at": now, "processed_at": now}).Error; err != nil {
			return err
		}
		doc.UpdatedAt = now
		return nil
	})
}

// NULL means no committed replacement. An empty array means cleanup completed.
// Retrying a committed task must never replace newer content a second time.
func (s *knowledgeService) finishFAQReplacement(ctx context.Context, kb *types.KnowledgeBase, doc *types.Knowledge, model embedding.Embedder, taskID string, recheck func(*gorm.DB) error) (bool, error) {
	var row struct{ Cleanup types.JSON }
	q := s.db.WithContext(ctx).Table("task_scopes").Where("id=? AND source_id=? AND kind=?", taskID, kb.ID, types.TypeFAQImport)
	if err := q.Select("faq_cleanup AS cleanup").Take(&row).Error; err != nil {
		return false, err
	}
	if len(row.Cleanup) == 0 {
		return false, nil
	}
	var ids []string
	if err := json.Unmarshal(row.Cleanup, &ids); err != nil {
		return true, err
	}
	if len(ids) == 0 {
		return true, nil
	}
	if err := recheck(s.db); err != nil {
		return true, err
	}
	engine, err := retriever.CreateRetrieveEngineForKB(ctx, s.retrieveEngine, s.ownership, kb.VectorStoreID)
	if err != nil {
		return true, err
	}
	if err := engine.DeleteByChunkIDList(ctx, ids, model.GetDimensions(), types.KnowledgeTypeFAQ); err != nil {
		return true, err
	}
	return true, s.db.WithContext(ctx).Table("task_scopes").Where("id=? AND source_id=?", taskID, doc.KnowledgeBaseID).Update("faq_cleanup", "[]").Error
}
