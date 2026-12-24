package interfaces

import (
	"context"
	"time"

	"github.com/somnifex/wekbgo/internal/types"
)

type CredentialVaultRepository interface {
	Create(ctx context.Context, item *types.CredentialVaultItem) error
	Get(ctx context.Context, userID, id string) (*types.CredentialVaultItem, error)
	FindBySiteUsername(ctx context.Context, userID, site, username string,
	) (*types.CredentialVaultItem, error)
	List(ctx context.Context, userID, site string) ([]*types.CredentialVaultItem, error)
	Count(ctx context.Context, userID string) (int64, error)
	Update(ctx context.Context, item *types.CredentialVaultItem) error
	Delete(ctx context.Context, userID, id string) (bool, error)
	Touch(ctx context.Context, userID, id string, at time.Time) error
}
