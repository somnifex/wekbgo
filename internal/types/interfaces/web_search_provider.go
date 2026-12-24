package interfaces

import (
	"context"

	"github.com/somnifex/wekbgo/internal/types"
)

// WebSearchProviderRepository defines the repository interface for web search provider CRUD
type WebSearchProviderRepository interface {
	Create(ctx context.Context, provider *types.WebSearchProviderEntity) error
	GetByID(ctx context.Context, id string) (*types.WebSearchProviderEntity, error)
	GetDefault(ctx context.Context) (*types.WebSearchProviderEntity, error)
	List(ctx context.Context) ([]*types.WebSearchProviderEntity, error)
	Update(ctx context.Context, provider *types.WebSearchProviderEntity) error
	// PatchSettings updates only explicitly selected display/default fields.
	PatchSettings(ctx context.Context, provider *types.WebSearchProviderEntity, fields []string) error
	// Delete deletes a web search provider (soft delete)
	Delete(ctx context.Context, id string) error
}

type WebSearchProviderService interface {
	CreateProvider(ctx context.Context, provider *types.WebSearchProviderEntity) error
	UpdateProvider(ctx context.Context, provider *types.WebSearchProviderEntity) error
	// PatchProviderSettings preserves connection parameters and omitted settings.
	PatchProviderSettings(ctx context.Context, provider *types.WebSearchProviderEntity, fields []string) error
	DeleteProvider(ctx context.Context, id string) error

	// UpdateProviderCredentials writes one or more credential fields.
	// apiKey nil means "do not touch"; empty string is a no-op (clearing
	// goes through ClearProviderCredential). Returns the updated entity.
	UpdateProviderCredentials(
		ctx context.Context, id string, apiKey *string,
	) (*types.WebSearchProviderEntity, error)
	// ClearProviderCredential removes a single credential field. Currently
	// only "api_key" is recognized. Idempotent on already-empty fields.
	ClearProviderCredential(ctx context.Context, id, field string) error
}
