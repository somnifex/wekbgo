package file

import (
	"context"
	"errors"
	"testing"

	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type failingStorageResolver struct {
	interfaces.StorageBackendResolver
}

func (failingStorageResolver) ResolveFileService(context.Context, string, string, string) (interfaces.FileService, string, error) {
	return nil, "", errors.New("instance unavailable")
}

func TestResolveInstanceFileServiceDoesNotFallBackWhenInstanceIsUnavailable(t *testing.T) {
	service, provider, ok := ResolveInstanceFileService(
		context.Background(), "test", "instance-7", "local", "", failingStorageResolver{},
	)
	require.False(t, ok)
	require.Nil(t, service)
	require.Empty(t, provider)
}

func TestResolveInstanceFileServiceRequiresInstanceAndResolver(t *testing.T) {
	service, provider, ok := ResolveInstanceFileService(context.Background(), "test", "", "local", "", failingStorageResolver{})
	require.False(t, ok)
	require.Nil(t, service)
	require.Empty(t, provider)
	service, provider, ok = ResolveInstanceFileService(context.Background(), "test", "instance", "local", "", nil)
	require.False(t, ok)
	require.Nil(t, service)
	require.Empty(t, provider)
}

type emptyStorageResolver struct {
	interfaces.StorageBackendResolver
}

func (emptyStorageResolver) ResolveFileService(context.Context, string, string, string) (interfaces.FileService, string, error) {
	return nil, "local", nil
}
func TestResolveInstanceFileServiceRejectsEmptyResult(t *testing.T) {
	service, provider, ok := ResolveInstanceFileService(context.Background(), "test", "instance", "local", "", emptyStorageResolver{})
	require.False(t, ok)
	require.Nil(t, service)
	require.Empty(t, provider)
}
