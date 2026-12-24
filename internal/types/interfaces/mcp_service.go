package interfaces

import (
	"context"

	"github.com/somnifex/wekbgo/internal/types"
)

// MCPServiceRepository defines the interface for MCP service data access
type MCPServiceRepository interface {
	// Create creates a new MCP service
	Create(ctx context.Context, service *types.MCPService) error

	GetByID(ctx context.Context, id string) (*types.MCPService, error)

	List(ctx context.Context) ([]*types.MCPService, error)

	ListEnabled(ctx context.Context) ([]*types.MCPService, error)

	ListByIDs(ctx context.Context, ids []string) ([]*types.MCPService, error)

	// Update updates an MCP service
	Update(ctx context.Context, service *types.MCPService) error

	// Delete deletes an MCP service (soft delete)
	Delete(ctx context.Context, id string) error
}

// MCPServiceService defines the interface for MCP service business logic
type MCPServiceService interface {
	// CreateMCPService creates a new MCP service
	CreateMCPService(ctx context.Context, service *types.MCPService) error

	// GetMCPServiceByID retrieves an MCP service by ID
	GetMCPServiceByID(ctx context.Context, id string) (*types.MCPService, error)

	ListMCPServices(ctx context.Context) ([]*types.MCPService, error)

	// ListMCPMetadataSummaries returns persisted directory counts for the list UI.
	ListMCPMetadataSummaries(context.Context, uint64, []*types.MCPService) (map[string]*types.MCPMetadataSummary, error)

	// ListMCPServicesByIDs retrieves multiple MCP services by IDs
	ListMCPServicesByIDs(ctx context.Context, ids []string) ([]*types.MCPService, error)

	// UpdateMCPService updates an MCP service. updateFields records presence for
	// scalar fields whose zero values cannot represent omission. Supported keys
	// are "name", "description", "usage_instructions", "enabled", "auth_type",
	// and "api_key_header"; a nil map means none of those
	// scalar fields were provided.
	UpdateMCPService(
		ctx context.Context,
		service *types.MCPService,
		updateFields map[string]bool,
	) error

	// DeleteMCPService deletes an MCP service
	DeleteMCPService(ctx context.Context, id string) error

	// TestMCPService tests the connection to an MCP service and returns available tools/resources
	TestMCPService(ctx context.Context, id string) (*types.MCPTestResult, error)

	// GetMCPServiceTools retrieves the list of tools from an MCP service
	GetMCPServiceTools(ctx context.Context, id string) ([]*types.MCPTool, error)

	// GetMCPServiceResources retrieves the list of resources from an MCP service
	GetMCPServiceResources(ctx context.Context, id string) ([]*types.MCPResource, error)

	// UpdateMCPCredentials writes one or more credential fields on the auth
	// config. Nil pointer means "do not touch this field". Returns the updated
	// service (with current AuthConfig) so the handler can derive the
	// configured/not-configured metadata for the response.
	//
	// Implementations MUST close any active MCP client connection for this
	// service so the next upstream call reconnects with the new credential.
	UpdateMCPCredentials(
		ctx context.Context, id string, apiKey, token, clientSecret *string,
	) (*types.MCPService, error)

	// ClearMCPCredential removes a single credential field. field must be
	// "api_key", "token" or "client_secret"; other values must be rejected by
	// the caller.
	// Implementations MUST close any active MCP client connection for this
	// service. Clearing a field that is already empty is a no-op (no error).
	ClearMCPCredential(ctx context.Context, id, field string) error
}
