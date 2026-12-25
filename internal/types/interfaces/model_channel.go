package interfaces

import (
	"context"
	"github.com/somnifex/wekbgo/internal/types"
)

type ModelChannelRepository interface {
	List(context.Context, string) ([]types.ModelChannel, error)
	Get(context.Context, string) (*types.ModelChannel, error)
	ExistsByName(ctx context.Context, name, excludeID string) (bool, error)
	Create(context.Context, *types.ModelChannel) error
	Update(context.Context, *types.ModelChannel) error
	Delete(context.Context, string) error
	WithLock(context.Context, string, func(*types.ModelChannel, ModelChannelRepository, ModelRepository) error) error
}
