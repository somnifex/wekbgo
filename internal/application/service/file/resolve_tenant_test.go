package file

import (
	"context"
	"errors"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type failingStorageResolver struct {
	interfaces.StorageBackendResolver
}

func (failingStorageResolver) ResolveFileService(context.Context, *types.Tenant, string, string, string) (interfaces.FileService, string, error) {
	return nil, "", errors.New("instance unavailable")
}

func TestResolveTenantFileServiceDoesNotFallBackWhenInstanceIsUnavailable(t *testing.T) {
	service, provider, ok := ResolveTenantFileService(
		context.Background(), "test", &types.Tenant{ID: 7}, "instance-7", "local", "", failingStorageResolver{},
	)
	require.False(t, ok)
	require.Nil(t, service)
	require.Empty(t, provider)
}

func TestResolveTenantFileServiceRequiresTenantAndResolver(t *testing.T) {
	service, provider, ok := ResolveTenantFileService(context.Background(), "test", nil, "instance", "local", "", failingStorageResolver{})
	require.False(t, ok)
	require.Nil(t, service)
	require.Empty(t, provider)
	service, provider, ok = ResolveTenantFileService(context.Background(), "test", &types.Tenant{ID: 7}, "instance", "local", "", nil)
	require.False(t, ok)
	require.Nil(t, service)
	require.Empty(t, provider)
}

type emptyStorageResolver struct {
	interfaces.StorageBackendResolver
}

func (emptyStorageResolver) ResolveFileService(context.Context, *types.Tenant, string, string, string) (interfaces.FileService, string, error) {
	return nil, "local", nil
}
func TestResolveTenantFileServiceRejectsEmptyResult(t *testing.T) {
	service, provider, ok := ResolveTenantFileService(context.Background(), "test", &types.Tenant{ID: 7}, "instance", "local", "", emptyStorageResolver{})
	require.False(t, ok)
	require.Nil(t, service)
	require.Empty(t, provider)
}
