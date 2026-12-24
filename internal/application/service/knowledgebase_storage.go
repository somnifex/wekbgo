package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	secutils "github.com/somnifex/wekbgo/internal/utils"
)

// resolveKBDeleteFiles 在删除索引与切片前固定文件的存储实例。
// 资源与带实例的路径使用各自的绑定，普通路径只能使用软删除前的快照。
func (s *knowledgeBaseService) resolveKBDeleteFiles(
	ctx context.Context, payload types.KBDeletePayload, knowledge []*types.Knowledge, imageURLs []string,
) (map[string]interfaces.FileService, error) {
	kb := &types.KnowledgeBase{ID: payload.KnowledgeBaseID, TenantID: payload.TenantID}
	if id := strings.TrimSpace(payload.StorageBackendID); id != "" {
		kb.StorageBackendID = &id
	}
	kb.SetStorageProvider(payload.StorageProvider)
	storage := knowledgeStorage{tenantRepo: s.tenantRepo, resolver: s.storageResolver, catalog: s.resourceCatalog}
	files := make(map[string]interfaces.FileService, len(knowledge)+len(imageURLs))
	add := func(path string) error {
		if _, exists := files[path]; exists || path == "" {
			return nil
		}
		_, resource := types.ParseResourcePath(path)
		if resource {
			if s.resourceCatalog == nil {
				return fmt.Errorf("资源目录不可用")
			}
			resolve := s.resourceCatalog.Resolve
			if bindings, ok := s.resourceCatalog.(interfaces.ResourceStorageBindingResolver); ok {
				resolve = bindings.ResolveStorageBinding
			}
			stored, err := resolve(ctx, path)
			if errors.Is(err, types.ErrStoredResourceNotFound) {
				// 上次尝试已删除文件，但知识删除事务可能还没有提交。
				files[path] = nil
				return nil
			}
			if err != nil {
				return fmt.Errorf("读取资源存储绑定失败: %w", err)
			}
			if stored == nil || stored.TenantID != payload.TenantID || strings.TrimSpace(stored.StorageBackendID) == "" || strings.TrimSpace(stored.Provider) == "" {
				return fmt.Errorf("待清理资源所属租户或存储绑定不完整")
			}
			fileService, err := storage.resolve(ctx, stored.TenantID, stored.StorageBackendID, stored.Provider)
			if err != nil {
				return err
			}
			files[path] = fileService
			return nil
		}
		if err := secutils.ValidateStoragePathTenant(path, payload.TenantID); err != nil {
			return fmt.Errorf("待清理文件所属租户不一致: %w", err)
		}
		_, _, scoped := types.ParseStorageBackendPath(path)
		if !scoped && kb.StorageBackendID == nil {
			return fmt.Errorf("删除任务缺少知识库存储实例快照")
		}
		fileService, err := storage.forPath(ctx, kb, path)
		if err != nil {
			return err
		}
		files[path] = fileService
		return nil
	}
	for _, row := range knowledge {
		if row == nil || row.TenantID != payload.TenantID || row.KnowledgeBaseID != payload.KnowledgeBaseID {
			return nil, fmt.Errorf("删除任务的知识所属范围不一致")
		}
		if err := add(row.FilePath); err != nil {
			return nil, fmt.Errorf("解析文档清理实例失败: %w", err)
		}
	}
	for _, path := range imageURLs {
		// 网页引用和内联图片不由本项目的存储服务管理。
		if !isStoredImageURL(path) {
			continue
		}
		if err := add(path); err != nil {
			return nil, fmt.Errorf("解析图片清理实例失败: %w", err)
		}
	}
	return files, nil
}

// deleteKBDeleteFiles 释放原件与派生文件的知识引用，其他所有者仍在使用时保留文件。
// 失败返回给任务重试。资源引用仅在清理事务成功时释放。
func (s *knowledgeBaseService) deleteKBDeleteFiles(
	ctx context.Context, tenantID uint64, knowledgeIDs []string, files map[string]interfaces.FileService,
) error {
	for path, fileService := range files {
		if fileService == nil {
			continue
		}
		if _, resource := types.ParseResourcePath(path); resource {
			cleaner, ok := s.resourceCatalog.(interfaces.ResourceOwnerCleaner)
			if !ok {
				return fmt.Errorf("资源目录不支持可重试清理")
			}
			if err := cleaner.DeleteForOwners(ctx, tenantID, path, types.ResourceOwnerKnowledge, knowledgeIDs, func(physical string) error {
				return fileService.DeleteFile(ctx, physical)
			}); err != nil {
				return fmt.Errorf("清理资源文件失败: %w", err)
			}
			continue
		}
		if err := fileService.DeleteFile(ctx, path); err != nil {
			return fmt.Errorf("删除存储文件失败: %w", err)
		}
	}
	return nil
}
