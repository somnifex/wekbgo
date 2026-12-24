package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DeleteForOwners 每次只锁定一份资源。外部删除失败或事务回滚时，引用仍可供任务再次发现。
func (r *resourceRepository) DeleteForOwners(ctx context.Context, tenantID uint64, handle, ownerType string, ownerIDs []string, deleteFile func(string) error) error {
	if tenantID == 0 || strings.TrimSpace(handle) == "" || strings.TrimSpace(ownerType) == "" || len(ownerIDs) == 0 || deleteFile == nil {
		return fmt.Errorf("资源清理缺少租户、所有者或删除操作")
	}
	for _, id := range ownerIDs {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("资源清理所有者标识不能为空")
		}
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var resource types.StoredResource
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND handle = ? AND state = ?", tenantID, handle, types.ResourceStateActive).
			First(&resource).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		// 引用释放与资源状态变更共用事务。删除文件失败时，派生图片不会失去清理依据。
		if err := tx.Where("tenant_id = ? AND resource_id = ? AND owner_type = ? AND owner_id IN ?", tenantID, resource.ID, ownerType, ownerIDs).
			Delete(&types.ResourceBinding{}).Error; err != nil {
			return err
		}
		var remaining int64
		if err := tx.Model(&types.ResourceBinding{}).Where("resource_id = ?", resource.ID).Count(&remaining).Error; err != nil {
			return err
		}
		if remaining > 0 {
			return nil
		}
		if err := deleteFile(resource.PhysicalPath); err != nil {
			return err
		}
		return tx.Model(&types.StoredResource{}).Where("id = ? AND tenant_id = ?", resource.ID, tenantID).
			Updates(map[string]any{"state": types.ResourceStateDeleted, "deleted_at": time.Now()}).Error
	})
}
