package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
)

// UpdateKnowledgeForTransfer is a compare-and-swap checkpoint. Full-row Save
// could resurrect a deleted document or overwrite a concurrently moved row.
// Accounting changes are committed with the checkpoint, making retry cleanup
// safe even if the worker crashes between the database and queue operations.
func (r *knowledgeRepository) UpdateKnowledgeForTransfer(ctx context.Context, before, after *types.Knowledge) error {
	if before == nil || after == nil || before.ID == "" || before.ID != after.ID || before.KnowledgeBaseID == "" || after.KnowledgeBaseID == "" {
		return fmt.Errorf("invalid knowledge transfer checkpoint")
	}
	// PostgreSQL persists timestamps at microsecond precision. Keep the returned
	// checkpoint identical to storage so the next CAS in this task can match it.
	after.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	var storedUpdatedAt time.Time
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&types.Knowledge{}).
			Where("id = ? AND knowledge_base_id = ? AND parse_status = ? AND "+
				"updated_at = ?",
				before.ID,

				before.KnowledgeBaseID,
				before.ParseStatus,
				before.UpdatedAt).
			Updates(map[string]any{
				"knowledge_base_id": after.KnowledgeBaseID, "parse_status": after.ParseStatus,
				"metadata": after.Metadata, "storage_size": after.StorageSize, "updated_at": after.UpdatedAt,
				"enable_status": after.EnableStatus, "embedding_model_id": after.EmbeddingModelID,
				"description":   after.Description,
				"processed_at":  after.ProcessedAt,
				"error_message": after.ErrorMessage,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fmt.Errorf("knowledge changed during transfer")
		}
		// Change the parent, child rows and tag relations together. A failed
		// checkpoint must not detach chunks or tags from the source.
		if before.KnowledgeBaseID != after.KnowledgeBaseID {
			if err := tx.Model(&types.Chunk{}).Where("knowledge_id = ? AND knowledge_base_id = ?", before.ID, before.KnowledgeBaseID).
				Updates(map[string]any{"knowledge_base_id": after.KnowledgeBaseID, "tag_id": ""}).Error; err != nil {
				return err
			}
			if err := tx.Where("knowledge_id = ?", before.ID).Delete(&types.KnowledgeTagRelation{}).Error; err != nil {
				return err
			}
		}
		var stored struct{ UpdatedAt time.Time }
		if err := tx.Model(&types.Knowledge{}).Select("updated_at").
			Where("id = ?", after.ID).Take(&stored).Error; err != nil {
			return err
		}
		storedUpdatedAt = stored.UpdatedAt
		return nil
	})
	if err == nil {
		after.UpdatedAt = storedUpdatedAt
	}
	return err
}
