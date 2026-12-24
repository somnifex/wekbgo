package repository

import (
	"context"
	"errors"
	"time"

	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
)

type mcpEndpointRepository struct {
	db *gorm.DB
}

// NewMCPEndpointRepository creates a GORM-backed MCP endpoint repository.
func NewMCPEndpointRepository(db *gorm.DB) interfaces.MCPEndpointRepository {
	return &mcpEndpointRepository{db: db}
}

func (r *mcpEndpointRepository) Create(ctx context.Context, ep *types.MCPEndpoint) error {
	return r.db.WithContext(ctx).Create(ep).Error
}

func (r *mcpEndpointRepository) GetByID(ctx context.Context, id string) (*types.MCPEndpoint, error) {
	var ep types.MCPEndpoint
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&ep).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ep, nil
}

func (r *mcpEndpointRepository) GetByTokenHash(ctx context.Context, tokenHash string) (*types.MCPEndpoint, error) {
	if tokenHash == "" {
		return nil, nil
	}
	var ep types.MCPEndpoint
	err := r.db.WithContext(ctx).Where("token_hash = ?", tokenHash).First(&ep).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ep, nil
}

func (r *mcpEndpointRepository) ListAll(ctx context.Context) ([]*types.MCPEndpoint, error) {
	var rows []*types.MCPEndpoint
	err := r.db.WithContext(ctx).
		Order("created_at DESC").
		Find(&rows).Error
	return rows, err
}

func (r *mcpEndpointRepository) Update(ctx context.Context, ep *types.MCPEndpoint) error {
	return endpointWriteResult(r.db.WithContext(ctx).Model(ep).
		Where("id = ? AND updated_at = ?", ep.ID, ep.UpdatedAt).
		Select("Name", "Description", "Enabled", "TokenHash", "TokenHint", "KnowledgeBaseIDs", "Tools", "DefaultAgentID", "RateLimitPerMinute", "UpdatedAt").Updates(ep))
}

func (r *mcpEndpointRepository) Delete(ctx context.Context, ep *types.MCPEndpoint) error {
	return endpointWriteResult(r.db.WithContext(ctx).
		Where("id = ? AND updated_at = ?", ep.ID, ep.UpdatedAt).
		Delete(&types.MCPEndpoint{}))
}

func endpointWriteResult(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return apperrors.NewConflictError("endpoint changed, reload and retry")
	}
	return nil
}

func (r *mcpEndpointRepository) TouchLastUsed(ctx context.Context, id string) error {
	now := time.Now()
	return r.db.WithContext(ctx).
		Model(&types.MCPEndpoint{}).
		Where("id = ?", id).
		UpdateColumn("last_used_at", now).Error
}
