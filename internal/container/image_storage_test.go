package container

import (
	"context"
	"testing"

	filesvc "github.com/somnifex/wekbgo/internal/application/service/file"
	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type imageStorage struct {
	interfaces.TenantRepository
	interfaces.StorageBackendResolver
	interfaces.ResourceCatalog
	row     *types.StoredResource
	service interfaces.FileService
	lookups int
}

func (s *imageStorage) ResolvePath(_ context.Context, path string) (string, *types.StoredResource, error) {
	if s.row != nil {
		return s.row.PhysicalPath, s.row, nil
	}
	return path, nil, nil
}

func (s *imageStorage) GetTenantByID(_ context.Context, id uint64) (*types.Tenant, error) {
	s.lookups++
	return &types.Tenant{ID: id}, nil
}

func (s *imageStorage) ResolveFileService(_ context.Context, tenant *types.Tenant, id, provider, _ string) (interfaces.FileService, string, error) {
	if tenant.ID != 7 || id != "images" || provider != "local" {
		return nil, "", nil
	}
	return s.service, provider, nil
}

func TestImageResolverRequiresConsistentInstance(t *testing.T) {
	old := api.LocalImageResolver
	t.Cleanup(func() { api.LocalImageResolver = old })
	s := &imageStorage{service: filesvc.NewBackendScopedFileService("images", filesvc.NewLocalFileService(t.TempDir(), ""))}
	registerChatLocalImageResolver(s, s, s)
	path, err := s.service.SaveBytes(context.Background(), []byte("image"), 7, "kb/image.png", false)
	require.NoError(t, err)
	_, inner, scoped := types.ParseStorageBackendPath(path)
	require.True(t, scoped)
	_, ok := api.LocalImageResolver(inner)
	require.False(t, ok)
	const ref = "resource://abcdefghijklmnopqrstuv"
	s.row = &types.StoredResource{TenantID: 7, Provider: "local", StorageBackendID: "other", PhysicalPath: path}
	_, ok = api.LocalImageResolver(ref)
	require.False(t, ok)
	require.Zero(t, s.lookups)
	s.row.StorageBackendID, s.row.PhysicalPath = "images", inner
	data, ok := api.LocalImageResolver(ref)
	require.True(t, ok)
	require.Equal(t, "image", string(data))
	s.row = nil
	data, ok = api.LocalImageResolver(path)
	require.True(t, ok)
	require.Equal(t, "image", string(data))
}
