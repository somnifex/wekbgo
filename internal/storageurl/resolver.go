package storageurl

import (
	"context"
	"os"
	"strings"

	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

// LocalStorageBaseDir is the on-disk root used when a reference resolves to the
// local provider.
func LocalStorageBaseDir() string {
	baseDir := strings.TrimSpace(os.Getenv("LOCAL_STORAGE_BASE_DIR"))
	if baseDir == "" {
		baseDir = "/data/files"
	}
	return baseDir
}

type fileServiceKey struct {
	tenantID  uint64
	backendID string
	provider  string
}

// FileServiceResolver resolves and caches one FileService per owner and storage instance.
// The cache is scoped to a single request or outbound message so a long answer
// with many images does not re-create an SDK client per reference.
//
// Not safe for concurrent use; Rewriter drives it from one goroutine at a time.
type FileServiceResolver struct {
	tenant          *types.Tenant
	storageResolver interfaces.StorageBackendResolver
	resourceCatalog interfaces.ResourceCatalog
	tenantService   interfaces.TenantService
	ctx             context.Context
	cache           map[fileServiceKey]interfaces.FileService
	owners          map[uint64]*types.Tenant
	authorize       func(context.Context, string) error
}

// NewFileServiceResolver builds a resolver for tenant and registered storage instances.
// WithResources enables owner/instance routing for resource:// handles.
func NewFileServiceResolver(
	tenant *types.Tenant,
	storageResolvers ...interfaces.StorageBackendResolver,
) *FileServiceResolver {
	resolver := &FileServiceResolver{
		tenant: tenant,
		ctx:    context.Background(),
		cache:  make(map[fileServiceKey]interfaces.FileService),
		owners: make(map[uint64]*types.Tenant),
	}
	if len(storageResolvers) > 0 {
		resolver.storageResolver = storageResolvers[0]
	}
	return resolver
}

// WithResources enables routing resource handles through their recorded owner
// and storage instance. Callers must already be authorized to expose the
// references; this only selects storage and does not grant resource access.
func (r *FileServiceResolver) WithResources(
	catalog interfaces.ResourceCatalog,
	tenants interfaces.TenantService,
) *FileServiceResolver {
	r.resourceCatalog = catalog
	r.tenantService = tenants
	return r
}

// WithAuthorization gates every reference before any storage credentials are
// selected. Model output and editable Markdown are not authorization evidence.
func (r *FileServiceResolver) WithAuthorization(authorize func(context.Context, string) error) *FileServiceResolver {
	r.authorize = authorize
	return r
}

// WithContext sets the context used for backend lookups and their logs.
func (r *FileServiceResolver) WithContext(ctx context.Context) *FileServiceResolver {
	if ctx != nil {
		r.ctx = ctx
	}
	return r
}

// ResolveFileService implements Resolver.
func (r *FileServiceResolver) ResolveFileService(filePath string) interfaces.FileService {
	if r.authorize != nil {
		if err := r.authorize(r.ctx, filePath); err != nil {
			logger.Warnf(r.ctx, "resource URL access denied: src=%s err=%v", filePath, err)
			return nil
		}
	}
	if _, ok := types.ParseResourcePath(filePath); ok {
		if r.resourceCatalog != nil {
			return r.resolveResource(filePath)
		}
		return nil
	}
	backendID, _, _ := types.ParseStorageBackendPath(filePath)
	provider := types.ParseProviderScheme(filePath)
	if provider == "" || backendID == "" {
		return nil
	}
	return r.resolveStorage(r.tenant, backendID, provider)
}

func (r *FileServiceResolver) resolveResource(reference string) interfaces.FileService {
	resolve := r.resourceCatalog.Resolve
	if bindings, ok := r.resourceCatalog.(interfaces.ResourceStorageBindingResolver); ok {
		resolve = bindings.ResolveStorageBinding
	}
	resource, err := resolve(r.ctx, reference)
	if err != nil || resource == nil || resource.TenantID == 0 {
		logger.Warnf(r.ctx, "resolve resource storage failed: src=%s err=%v", reference, err)
		return nil
	}
	tenant := r.tenant
	if tenant == nil || tenant.ID != resource.TenantID {
		tenant = r.owners[resource.TenantID]
		if tenant == nil && r.tenantService != nil {
			tenant, err = r.tenantService.GetTenantByID(r.ctx, resource.TenantID)
		}
		if err != nil || tenant == nil || tenant.ID != resource.TenantID {
			logger.Warnf(r.ctx, "resolve resource owner failed: src=%s tenant_id=%d err=%v",
				reference, resource.TenantID, err)
			return nil
		}
		r.owners[resource.TenantID] = tenant
	}
	backendID := strings.TrimSpace(resource.StorageBackendID)
	provider := strings.ToLower(strings.TrimSpace(resource.Provider))
	if _, err := resource.StoragePath(); err != nil {
		return nil
	}
	// A registered resource belongs to this owner's backend. Failure must not
	// sign its physical path with unrelated process-global credentials.
	return r.resolveStorage(tenant, backendID, provider)
}

func (r *FileServiceResolver) resolveStorage(
	tenant *types.Tenant,
	backendID, provider string,
) interfaces.FileService {
	cacheKey := fileServiceKey{backendID: backendID, provider: provider}
	if tenant != nil {
		cacheKey.tenantID = tenant.ID
	}
	if svc, ok := r.cache[cacheKey]; ok {
		return svc
	}
	if r.storageResolver == nil || tenant == nil {
		return nil
	}
	svc, _, err := r.storageResolver.ResolveFileService(r.ctx, tenant, backendID, provider, LocalStorageBaseDir())
	if err != nil || svc == nil {
		logger.Warnf(r.ctx, "resolve storage backend failed: backend_id=%s provider=%s err=%v",
			backendID, provider, err)
		return nil
	}
	r.cache[cacheKey] = svc
	return svc
}

var _ Resolver = (*FileServiceResolver)(nil)
