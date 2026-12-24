package service

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

type storageTenantLookup interface {
	GetTenantByID(context.Context, uint64) (*types.Tenant, error)
}

// knowledgeStorage 只选择具体实例。调用入口负责校验知识库与资源的访问权限。
type knowledgeStorage struct {
	tenantRepo storageTenantLookup
	resolver   interfaces.StorageBackendResolver
	catalog    interfaces.ResourceCatalog
}

func (s knowledgeStorage) resolve(ctx context.Context, tenantID uint64, backendID, provider string) (interfaces.FileService, error) {
	if tenantID == 0 || s.resolver == nil {
		return nil, fmt.Errorf("知识库存储实例解析器或所属租户不可用")
	}
	if strings.TrimSpace(backendID) == "" {
		return nil, fmt.Errorf("知识库未绑定存储实例")
	}
	tenant, _ := ctx.Value(types.TenantInfoContextKey).(*types.Tenant)
	if tenant == nil || tenant.ID != tenantID {
		if s.tenantRepo == nil {
			return nil, fmt.Errorf("知识库存储所属租户不可用")
		}
		var err error
		tenant, err = s.tenantRepo.GetTenantByID(ctx, tenantID)
		if err != nil {
			return nil, fmt.Errorf("读取知识库存储所属租户失败: %w", err)
		}
	}
	if tenant == nil || tenant.ID != tenantID {
		return nil, fmt.Errorf("知识库存储所属租户不存在")
	}
	svc, _, err := s.resolver.ResolveFileService(ctx, tenant, backendID, provider, strings.TrimSpace(os.Getenv("LOCAL_STORAGE_BASE_DIR")))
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
	return s.resolve(ctx, kb.TenantID, storageBackendID(kb.StorageBackendID), kb.GetStorageProvider())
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
		return s.resolve(ctx, resource.TenantID, resource.StorageBackendID, resource.Provider)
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
	return s.resolve(ctx, kb.TenantID, backendID, provider)
}

func (s *knowledgeService) storage() knowledgeStorage {
	return knowledgeStorage{tenantRepo: s.tenantRepo, resolver: s.storageResolver, catalog: s.resourceCatalog}
}

func (s *knowledgeService) resolveFileService(ctx context.Context, kb *types.KnowledgeBase) (interfaces.FileService, error) {
	return s.storage().forKB(ctx, kb)
}

func (s *knowledgeService) resolveFileServiceForPath(ctx context.Context, kb *types.KnowledgeBase, filePath string) (interfaces.FileService, error) {
	return s.storage().forPath(ctx, kb, filePath)
}
