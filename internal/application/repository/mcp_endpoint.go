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
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if ep.ActionMode == "" {
			ep.ActionMode = types.ActionModeInherit
		}
		if ep.AuthorizationStatus == "" {
			ep.AuthorizationStatus = types.CredentialRoleBound
		}
		if err := tx.Create(ep).Error; err != nil {
			return err
		}
		if len(ep.UserRoleIDs) > 0 {
			bindings := make([]types.MCPEndpointRole, 0, len(ep.UserRoleIDs))
			for _, urID := range ep.UserRoleIDs {
				bindings = append(bindings, types.MCPEndpointRole{
					EndpointID: ep.ID,
					UserRoleID: urID,
				})
			}
			if err := tx.Create(&bindings).Error; err != nil {
				return err
			}
		}
		return nil
	})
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
	if err := r.hydrateEndpointRoles(ctx, []*types.MCPEndpoint{&ep}); err != nil {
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
	if err != nil {
		return nil, err
	}
	if err := r.hydrateEndpointRoles(ctx, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *mcpEndpointRepository) ListByHolder(ctx context.Context, holderUserID string) ([]*types.MCPEndpoint, error) {
	var rows []*types.MCPEndpoint
	err := r.db.WithContext(ctx).
		Where("holder_user_id = ?", holderUserID).
		Order("created_at DESC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	if err := r.hydrateEndpointRoles(ctx, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *mcpEndpointRepository) hydrateEndpointRoles(ctx context.Context, eps []*types.MCPEndpoint) error {
	if len(eps) == 0 {
		return nil
	}
	ids := make([]string, 0, len(eps))
	byID := make(map[string]*types.MCPEndpoint, len(eps))
	for _, ep := range eps {
		if ep == nil {
			continue
		}
		ids = append(ids, ep.ID)
		byID[ep.ID] = ep
	}
	var rows []types.MCPEndpointRole
	if err := r.db.WithContext(ctx).Where("endpoint_id IN ?", ids).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if ep, ok := byID[row.EndpointID]; ok {
			ep.UserRoleIDs = append(ep.UserRoleIDs, row.UserRoleID)
		}
	}
	return nil
}

func (r *mcpEndpointRepository) Update(ctx context.Context, ep *types.MCPEndpoint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(ep).
			Where("id = ? AND updated_at = ?", ep.ID, ep.UpdatedAt).
			Select("Name", "Description", "Enabled", "TokenHash", "TokenHint", "KnowledgeBaseIDs", "Tools", "DefaultAgentID", "RateLimitPerMinute", "ActionMode", "AllowedActions", "ExpiresAt", "AuthorizationStatus", "UpdatedAt").
			Updates(ep)
		if err := endpointWriteResult(res); err != nil {
			return err
		}
		if ep.UserRoleIDs != nil {
			if err := tx.Where("endpoint_id = ?", ep.ID).Delete(&types.MCPEndpointRole{}).Error; err != nil {
				return err
			}
			if len(ep.UserRoleIDs) > 0 {
				bindings := make([]types.MCPEndpointRole, 0, len(ep.UserRoleIDs))
				for _, urID := range ep.UserRoleIDs {
					bindings = append(bindings, types.MCPEndpointRole{
						EndpointID: ep.ID,
						UserRoleID: urID,
					})
				}
				if err := tx.Create(&bindings).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (r *mcpEndpointRepository) Delete(ctx context.Context, ep *types.MCPEndpoint) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("endpoint_id = ?", ep.ID).Delete(&types.MCPEndpointRole{}).Error; err != nil {
			return err
		}
		_ = tx.Model(&types.MCPEndpoint{}).Where("id = ?", ep.ID).UpdateColumn("authorization_status", types.CredentialRevoked).Error
		return endpointWriteResult(tx.
			Where("id = ? AND updated_at = ?", ep.ID, ep.UpdatedAt).
			Delete(&types.MCPEndpoint{}))
	})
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
