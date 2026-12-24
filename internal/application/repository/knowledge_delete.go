package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DeleteKnowledgeListWithStorageAccounting 只扣减本次实际删除的记录，事务失败时保留记录供任务重试。
func (r *knowledgeRepository) DeleteKnowledgeListWithStorageAccounting(ctx context.Context, tenantID uint64, kbID string, ids []string) error {
	if tenantID == 0 || strings.TrimSpace(kbID) == "" {
		return fmt.Errorf("删除知识缺少租户或知识库标识")
	}
	if len(ids) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []*types.Knowledge
		if err := tx.Select("id", "storage_size").
			Where("tenant_id = ? AND knowledge_base_id = ? AND id IN ?", tenantID, kbID, ids).
			Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		selected := make([]string, 0, len(rows))
		var size int64
		for _, row := range rows {
			selected = append(selected, row.ID)
			size += row.StorageSize
		}
		result := tx.Where("tenant_id = ? AND knowledge_base_id = ? AND id IN ?", tenantID, kbID, selected).
			Delete(&types.Knowledge{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != int64(len(rows)) {
			return fmt.Errorf("待删除知识发生变化")
		}
		if size == 0 {
			return nil
		}
		result = tx.Model(&types.Tenant{}).Where("id = ?", tenantID).
			UpdateColumn("storage_used", gorm.Expr("CASE WHEN storage_used - ? < 0 THEN 0 ELSE storage_used - ? END", size, size))
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return fmt.Errorf("待扣减用量的租户不存在")
		}
		return nil
	})
}
