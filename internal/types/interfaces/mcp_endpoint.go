package interfaces

import (
	"context"
	"time"

	"github.com/somnifex/wekbgo/internal/types"
)

type MCPEndpointRepository interface {
	Create(ctx context.Context, ep *types.MCPEndpoint) error
	GetByID(ctx context.Context, id string) (*types.MCPEndpoint, error)
	GetByTokenHash(ctx context.Context, tokenHash string) (*types.MCPEndpoint, error)
	ListAll(ctx context.Context) ([]*types.MCPEndpoint, error)
	ListByHolder(ctx context.Context, holderUserID string) ([]*types.MCPEndpoint, error)
	Update(ctx context.Context, ep *types.MCPEndpoint) error
	Delete(ctx context.Context, ep *types.MCPEndpoint) error
	TouchLastUsed(ctx context.Context, id string) error
}

// MCPEndpointUpdate carries the optional fields of an endpoint update. Nil
// means "leave unchanged" so a partial PUT does not reset a field.
type MCPEndpointUpdate struct {
	Name               *string
	Description        *string
	Enabled            *bool
	UserRoleIDs        *[]string
	ActionMode         *types.CredentialActionMode
	AllowedActions     *[]string
	ExpiresAt          *time.Time
	ClearExpiresAt     bool
	KnowledgeBaseIDs   *[]string
	Tools              *[]string
	DefaultAgentID     *string
	RateLimitPerMinute *int
}

type MCPEndpointService interface {
	// Create stores a new endpoint and returns it together with the one-time
	// plaintext token.
	Create(ctx context.Context, ep *types.MCPEndpoint) (*types.MCPEndpoint, string, error)
	Get(ctx context.Context, id string) (*types.MCPEndpoint, error)
	List(ctx context.Context) ([]*types.MCPEndpoint, error)
	Update(ctx context.Context, id string, upd MCPEndpointUpdate) (*types.MCPEndpoint, error)
	Delete(ctx context.Context, id string) error
	// RotateToken replaces the bearer token and returns the new plaintext.
	RotateToken(ctx context.Context, id string) (*types.MCPEndpoint, string, error)
	// Authenticate resolves a bearer token presented on the MCP surface to an
	// enabled endpoint whose ID matches. It returns ErrMCPEndpointNotFound or
	// ErrMCPEndpointDisabled style sentinels on failure.
	Authenticate(ctx context.Context, endpointID, token string) (*types.MCPEndpoint, error)
}
