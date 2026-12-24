package interfaces

import (
	"context"
	"time"

	"github.com/somnifex/wekbgo/internal/types"
)

type APIKeyCreateRequest struct {
	OwnerID          string
	ScopeType        types.APIKeyScopeType
	Name             string
	KnowledgeBaseIDs []string
	Capabilities     []string
	ExpiresAt        *time.Time
}

type APIKeyCreateResult struct {
	APIKey *types.APIKey
	Token  string
}

type APIKeyUpdateRequest struct {
	OwnerID          string
	APIKeyID         uint64
	Name             string
	KnowledgeBaseIDs []string
	Capabilities     []string
	ExpiresAt        *time.Time
}

type APIKeyRepository interface {
	CreateAPIKey(ctx context.Context, key *types.APIKey) error
	GetAPIKeyByHash(ctx context.Context, hash string) (*types.APIKey, error)
	ListAPIKeys(ctx context.Context) ([]*types.APIKey, error)
	ListPlatformAPIKeys(ctx context.Context) ([]*types.APIKey, error)
	UpdateAPIKey(ctx context.Context, id uint64, key *types.APIKey) (*types.APIKey, error)
	RevokeAPIKey(ctx context.Context, id uint64) error
	RevokePlatformAPIKey(ctx context.Context, id uint64) error
	UpdateAPIKeyLastUsed(ctx context.Context, id uint64, at time.Time) error
}

type APIKeyService interface {
	CreateAPIKey(ctx context.Context, req APIKeyCreateRequest) (*APIKeyCreateResult, error)
	AuthenticateAPIKey(ctx context.Context, token string) (*types.APIKey, error)
	ListAPIKeys(ctx context.Context) ([]*types.APIKey, error)
	ListPlatformAPIKeys(ctx context.Context) ([]*types.APIKey, error)
	UpdateAPIKey(ctx context.Context, req APIKeyUpdateRequest) (*types.APIKey, error)
	RevokeAPIKey(ctx context.Context, id uint64) error
	RevokePlatformAPIKey(ctx context.Context, id uint64) error
}
