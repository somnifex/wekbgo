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
func (r *knowledgeRepository) DeleteKnowledgeListWithStorageAccounting(ctx context.Context, kbID string, ids []string) error {
	if strings.TrimSpace(kbID) == "" {
		return fmt.Errorf("删除知识缺少知识库标识")
	}
	if len(ids) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []*types.Knowledge
		if err := tx.Select("id").
			Where("knowledge_base_id = ? AND id IN ?", kbID, ids).
			Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		selected := make([]string, 0, len(rows))

		for _, row := range rows {
			selected = append(selected, row.ID)

		}
		result := tx.Where("knowledge_base_id = ? AND id IN ?", kbID, selected).
			Delete(&types.Knowledge{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != int64(len(rows)) {
			return fmt.Errorf("待删除知识发生变化")
		}
		return nil
	})
}
