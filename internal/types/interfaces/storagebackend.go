package interfaces

import (
	"context"

	"github.com/somnifex/wekbgo/internal/types"
)

type StorageBackendRepository interface {
	Create(ctx context.Context, backend *types.StorageBackend) error
	GetByID(ctx context.Context, id string) (*types.StorageBackend, error)
	List(ctx context.Context) ([]*types.StorageBackend, error)
	Update(ctx context.Context, backend *types.StorageBackend) error
	Delete(ctx context.Context, id string) error
}

type StorageBackendService interface {
	Create(ctx context.Context, backend *types.StorageBackend) error
	Update(ctx context.Context, backend *types.StorageBackend) error
	Delete(ctx context.Context, id string) error
	SetDefault(ctx context.Context, id string) error
	Test(ctx context.Context, backend *types.StorageBackend) error
}

type StorageBackendResolver interface {
	ResolveFileService(ctx context.Context, backendID, provider, localBaseDir string) (FileService, string, error)
	ResolveBackend(ctx context.Context, backendID, provider string) (*types.StorageBackend, error)
}
