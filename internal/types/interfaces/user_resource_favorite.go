package interfaces

import (
	"context"

	"github.com/somnifex/wekbgo/internal/types"
)

type UserResourceFavoriteRepository interface {
	List(ctx context.Context, userID string, resourceType string) ([]*types.UserResourceFavorite, error)
	// Add upserts a favorite (no-op if already present). Returns whether
	// a new row was actually inserted so the service layer can decide
	// whether to emit an audit event.
	Add(ctx context.Context, userID string, resourceType, resourceID string) (created bool, err error)
	// Remove deletes a favorite; returns whether anything was deleted.
	Remove(ctx context.Context, userID string, resourceType, resourceID string) (removed bool, err error)
	// IsFavorite exists for the rare RPC where the caller wants a single
	// boolean rather than the full list (e.g. a future GET-by-id endpoint).
	IsFavorite(ctx context.Context, userID string, resourceType, resourceID string) (bool, error)
}

// UserResourceFavoriteService wraps the repository with input validation
// (resource type allowlist, non-empty id) so the handler stays thin.
type UserResourceFavoriteService interface {
	List(ctx context.Context, userID string, resourceType string) ([]*types.UserResourceFavorite, error)
	Add(ctx context.Context, userID string, resourceType, resourceID string) error
	Remove(ctx context.Context, userID string, resourceType, resourceID string) error
}
