package service

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

// knowledgeStorage 只选择具体实例。调用入口负责校验知识库与资源的访问权限。
type knowledgeStorage struct {
	resolver interfaces.StorageBackendResolver
	catalog  interfaces.ResourceCatalog
}

func (s knowledgeStorage) resolve(ctx context.Context, backendID, provider string) (interfaces.FileService, error) {
	if s.resolver == nil {
		return nil, fmt.Errorf("知识库存储实例解析器不可用")
	}
	if strings.TrimSpace(backendID) == "" {
		return nil, fmt.Errorf("知识库未绑定存储实例")
	}
	svc, _, err := s.resolver.ResolveFileService(ctx, backendID, provider, strings.TrimSpace(os.Getenv("LOCAL_STORAGE_BASE_DIR")))
	if err != nil {
		return nil, fmt.Errorf("解析知识库存储实例失败: %w", err)
	}
	if svc == nil {
		return nil, fmt.Errorf("知识库存储实例不可用")
	}
	return svc, nil
}

func (s knowledgeStorage) forKB(ctx context.Context, kb *types.KnowledgeBase) (interfaces.FileService, error) {
	if kb == nil {
		return nil, fmt.Errorf("知识库不存在，无法选择存储实例")
	}
	return s.resolve(ctx, storageBackendID(kb.StorageBackendID), kb.GetStorageProvider())
}

// forPath 优先读取资源登记的所属实例，不从旧配置或全局存储推断位置。
func (s knowledgeStorage) forPath(ctx context.Context, kb *types.KnowledgeBase, filePath string) (interfaces.FileService, error) {
	if _, ok := types.ParseResourcePath(filePath); ok {
		if s.catalog == nil {
			return nil, fmt.Errorf("资源目录不可用")
		}
		resolve := s.catalog.Resolve
		if bindings, ok := s.catalog.(interfaces.ResourceStorageBindingResolver); ok {
			resolve = bindings.ResolveStorageBinding
		}
		resource, err := resolve(ctx, filePath)
		if err != nil {
			return nil, fmt.Errorf("读取资源存储绑定失败: %w", err)
		}
		if resource == nil || strings.TrimSpace(resource.StorageBackendID) == "" {
			return nil, fmt.Errorf("资源未绑定存储实例")
		}
		if _, err := resource.StoragePath(); err != nil {
			return nil, err
		}
		return s.resolve(ctx, resource.StorageBackendID, resource.Provider)
	}
	if kb == nil {
		return nil, fmt.Errorf("知识库不存在，无法选择文件所属实例")
	}
	backendID, _, scoped := types.ParseStorageBackendPath(filePath)
	provider := types.ParseProviderScheme(filePath)
	if provider == "" {
		return nil, fmt.Errorf("文件路径缺少有效的存储提供商")
	}
	if !scoped {
		backendID = storageBackendID(kb.StorageBackendID)
	}
	return s.resolve(ctx, backendID, provider)
}

func (s *knowledgeService) storage() knowledgeStorage {
	return knowledgeStorage{resolver: s.storageResolver, catalog: s.resourceCatalog}
}

func (s *knowledgeService) resolveFileService(ctx context.Context, kb *types.KnowledgeBase) (interfaces.FileService, error) {
	return s.storage().forKB(ctx, kb)
}

func (s *knowledgeService) resolveFileServiceForPath(ctx context.Context, kb *types.KnowledgeBase, filePath string) (interfaces.FileService, error) {
	return s.storage().forPath(ctx, kb, filePath)
}
