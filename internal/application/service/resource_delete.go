package service

import (
	"context"
	"fmt"

	"github.com/somnifex/wekbgo/internal/types"
)

// DeleteForOwners 使用资源目录的原子清理，物理路径只交给预先选定的存储服务。
func (s *resourceCatalog) DeleteForOwners(ctx context.Context, tenantID uint64, reference, ownerType string, ownerIDs []string, deleteFile func(string) error) error {
	handle, ok := types.ParseResourcePath(reference)
	if !ok {
		return fmt.Errorf("资源引用无效")
	}
	return s.repo.DeleteForOwners(ctx, tenantID, handle, ownerType, ownerIDs, deleteFile)
}
