package service

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

func NewResourceCatalogWithStorage(
	repo interfaces.ResourceRepository,
	storage interfaces.StorageBackendRepository,
) interfaces.ResourceCatalog {
	global := types.StorageBackendFromEnvironment()
	if global != nil {
		switch global.Provider {
		case "local", "minio":
			global.Config.PathPrefix = ""
		case "s3", "oss", "obs":
			if global.Config.PathPrefix == "" {
				global.Config.PathPrefix = "wekbgo/"
			}
		}
		if global.Provider == "s3" {
			global.Config.ForcePathStyle = false // initRawFileService uses NewS3FileService.
		}
	}
	return &resourceCatalog{repo: repo, storage: storage, globalStorage: global}
}

func (s *resourceCatalog) globalBackendSnapshot() *types.StorageBackend {
	backend := *s.globalStorage

	// Credentials can rotate, but changing location creates a separate instance.
	identity := fmt.Sprintf("global-storage:%s:%t:%t:%s:%s",
		backend.Config.LocationKey(backend.Provider), backend.Config.UseSSL, backend.Config.ForcePathStyle,
		backend.Config.TempBucketName, backend.Config.TempRegion)
	backend.ID = uuid.NewSHA1(uuid.NameSpaceOID, []byte(identity)).String()
	backend.Name = fmt.Sprintf("System %s files (%s)", strings.ToUpper(backend.Provider), backend.ID[:8])
	return &backend
}

func (s *resourceCatalog) globalBackend(ctx context.Context) (*types.StorageBackend, error) {
	if s.storage == nil || s.globalStorage == nil {
		return nil, fmt.Errorf("global storage instance is unavailable")
	}
	backend := s.globalBackendSnapshot()
	existing, err := s.storage.GetByID(ctx, backend.ID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		if err := s.storage.Create(ctx, backend); err != nil {
			// Concurrent first writes converge on the same instance.
			existing, lookupErr := s.storage.GetByID(ctx, backend.ID)
			if lookupErr != nil || existing == nil || existing.Status != types.StorageBackendStatusActive {
				return nil, err
			}
			return existing, nil
		}
		return backend, nil
	}
	if existing.Status != types.StorageBackendStatusActive {
		return nil, fmt.Errorf("global storage instance is disabled")
	}
	if existing.Config != backend.Config {
		existing.Config = backend.Config
		if err := s.storage.Update(ctx, existing); err != nil {
			return nil, err
		}
	}
	return existing, nil
}

func (s *resourceCatalog) RegisterGlobal(
	ctx context.Context, physicalPath string, meta interfaces.ResourceRegistration,
) (string, error) {
	backend, err := s.globalBackend(ctx)
	if err != nil {
		return "", err
	}
	if !resourceMatchesBackend(physicalPath, backend) {
		return "", fmt.Errorf("resource does not match the global storage instance")
	}
	meta.StorageBackendID = backend.ID
	return s.Register(ctx, physicalPath, meta)
}

// ResolveStorageBinding 要求资源已经登记具体实例，读取时不补建历史绑定。
func (s *resourceCatalog) ResolveStorageBinding(
	ctx context.Context, reference string,
) (*types.StoredResource, error) {
	resource, err := s.Resolve(ctx, reference)
	if err != nil {
		return nil, err
	}
	if _, err := resource.StoragePath(); err != nil {
		return nil, err
	}
	// 只有与当前系统存储位置完全相同的实例才能刷新环境凭据。
	if s.globalStorage != nil && s.globalBackendSnapshot().ID == resource.StorageBackendID {
		if s.storage == nil {
			return nil, fmt.Errorf("bound global storage instance is unavailable")
		}
		backend, err := s.storage.GetByID(ctx, resource.StorageBackendID)
		if err != nil || backend == nil || backend.Status != types.StorageBackendStatusActive {
			return nil, fmt.Errorf("bound global storage instance is unavailable")
		}
		if _, err := s.globalBackend(ctx); err != nil {
			return nil, err
		}
	}
	return resource, nil
}

func resourceMatchesBackend(physical string, backend *types.StorageBackend) bool {
	u, err := url.Parse(physical)
	if err != nil || u.Scheme != backend.Provider || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if backend.Provider == "local" {
		// local:// paths omit the root/prefix, so different local roots are ambiguous.
		return true
	}
	if u.Host != backend.Config.BucketName &&
		(u.Host == "" || u.Host != backend.Config.TempBucketName) {
		return false
	}
	if backend.Provider == "cos" {
		region, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
		return region == backend.Config.Region ||
			(u.Host == backend.Config.TempBucketName && region == backend.Config.TempRegion)
	}
	return true
}
