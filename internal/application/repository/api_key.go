package repository

import (
	"context"
	"errors"
	"time"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrAPIKeyNotFound = errors.New("API key not found")

type apiKeyRepository struct {
	db *gorm.DB
}

func NewAPIKeyRepository(db *gorm.DB) interfaces.APIKeyRepository {
	return &apiKeyRepository{db: db}
}

func (r *apiKeyRepository) CreateAPIKey(ctx context.Context, key *types.APIKey) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockKeyOwner(tx, key); err != nil {
			return err
		}
		if key.IsPlatform() {
			key.HolderType = types.HolderTypePlatform
			key.HolderID = nil
			key.HolderUserID = nil
			key.AuthorizationStatus = types.CredentialRoleBound
		} else {
			if key.HolderType == "" {
				key.HolderType = types.HolderTypeUser
			}
			if key.ActionMode == "" {
				key.ActionMode = types.ActionModeInherit
			}
			if key.AuthorizationStatus == "" {
				key.AuthorizationStatus = types.CredentialRoleBound
			}
		}
		if err := tx.Create(key).Error; err != nil {
			return err
		}
		if len(key.UserRoleIDs) > 0 {
			bindings := make([]types.APIKeyRole, 0, len(key.UserRoleIDs))
			for _, urID := range key.UserRoleIDs {
				idCopy := urID
				bindings = append(bindings, types.APIKeyRole{
					APIKeyID:   key.ID,
					UserRoleID: &idCopy,
				})
			}
			if err := tx.Create(&bindings).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func lockKeyOwner(tx *gorm.DB, key *types.APIKey) error {
	scope := types.APIKeyScope{Capabilities: key.Capabilities}
	if !scope.HasCapability(types.APIKeyCapabilityManageKnowledgeBases) {
		key.OwnerID = ""
		return nil
	}
	if key.IsPlatform() || key.OwnerID == "" {
		return errors.New("an active account must be assigned to create knowledge bases")
	}
	return tx.Select("id").Clauses(clause.Locking{Strength: "SHARE"}).Where("id=? AND is_active", key.OwnerID).Take(&types.User{}).Error
}

func (r *apiKeyRepository) GetAPIKeyByID(ctx context.Context, id uint64) (*types.APIKey, error) {
	var key types.APIKey
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAPIKeyNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := r.hydrateAPIKeyRoles(ctx, []*types.APIKey{&key}); err != nil {
		return nil, err
	}
	return &key, nil
}

func (r *apiKeyRepository) GetAPIKeyByHash(ctx context.Context, hash string) (*types.APIKey, error) {
	var key types.APIKey
	err := r.db.WithContext(ctx).Session(&gorm.Session{SkipHooks: true}).
		Where("key_hash = ?", hash).
		First(&key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAPIKeyNotFound
	}
	if err != nil {
		return nil, err
	}
	return &key, nil
}

func (r *apiKeyRepository) ListAPIKeys(ctx context.Context) ([]*types.APIKey, error) {
	var keys []*types.APIKey
	err := r.db.WithContext(ctx).
		Where("scope_type = ? AND revoked_at IS NULL", types.APIKeyScopeApplication).
		Order("created_at DESC").
		Find(&keys).Error
	if err != nil {
		return nil, err
	}
	if err := r.hydrateAPIKeyRoles(ctx, keys); err != nil {
		return nil, err
	}
	return keys, nil
}

func (r *apiKeyRepository) ListAPIKeysByHolder(ctx context.Context, holderUserID string) ([]*types.APIKey, error) {
	var keys []*types.APIKey
	err := r.db.WithContext(ctx).
		Where("scope_type = ? AND holder_type = ? AND holder_user_id = ? AND revoked_at IS NULL",
			types.APIKeyScopeApplication, types.HolderTypeUser, holderUserID).
		Order("created_at DESC").
		Find(&keys).Error
	if err != nil {
		return nil, err
	}
	if err := r.hydrateAPIKeyRoles(ctx, keys); err != nil {
		return nil, err
	}
	return keys, nil
}

func (r *apiKeyRepository) hydrateAPIKeyRoles(ctx context.Context, keys []*types.APIKey) error {
	if len(keys) == 0 {
		return nil
	}
	ids := make([]uint64, 0, len(keys))
	byID := make(map[uint64]*types.APIKey, len(keys))
	for _, k := range keys {
		if k == nil {
			continue
		}
		ids = append(ids, k.ID)
		byID[k.ID] = k
	}
	var rows []types.APIKeyRole
	if err := r.db.WithContext(ctx).Where("api_key_id IN ? AND user_role_id IS NOT NULL", ids).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		if row.UserRoleID == nil {
			continue
		}
		if k, ok := byID[row.APIKeyID]; ok {
			k.UserRoleIDs = append(k.UserRoleIDs, *row.UserRoleID)
		}
	}
	return nil
}

func (r *apiKeyRepository) ListPlatformAPIKeys(ctx context.Context) ([]*types.APIKey, error) {
	var keys []*types.APIKey
	err := r.db.WithContext(ctx).
		Where("scope_type = ? AND revoked_at IS NULL", types.APIKeyScopePlatform).
		Order("created_at DESC").
		Find(&keys).Error
	return keys, err
}

func (r *apiKeyRepository) UpdateAPIKey(
	ctx context.Context, id uint64, update *types.APIKey,
) (*types.APIKey, error) {
	var updatedKey types.APIKey
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockKeyOwner(tx, update); err != nil {
			return err
		}
		res := tx.
			Model(&types.APIKey{}).
			Where("id = ? AND scope_type = ? AND revoked_at IS NULL",
				id, types.APIKeyScopeApplication).
			Updates(map[string]any{
				"name":               update.Name,
				"owner_id":           update.OwnerID,
				"knowledge_base_ids": update.KnowledgeBaseIDs,
				"capabilities":       update.Capabilities,
				"action_mode":        update.ActionMode,
				"allowed_actions":    update.AllowedActions,
				"expires_at":         update.ExpiresAt,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrAPIKeyNotFound
		}
		if update.UserRoleIDs != nil {
			if err := tx.Where("api_key_id = ?", id).Delete(&types.APIKeyRole{}).Error; err != nil {
				return err
			}
			if len(update.UserRoleIDs) > 0 {
				if err := tx.Model(&types.APIKey{}).Where("id = ?", id).Update("authorization_status", types.CredentialRoleBound).Error; err != nil {
					return err
				}
				bindings := make([]types.APIKeyRole, 0, len(update.UserRoleIDs))
				for _, urID := range update.UserRoleIDs {
					idCopy := urID
					bindings = append(bindings, types.APIKeyRole{
						APIKeyID:   id,
						UserRoleID: &idCopy,
					})
				}
				if err := tx.Create(&bindings).Error; err != nil {
					return err
				}
			}
		}
		return tx.Where("id=?", id).First(&updatedKey).Error
	})
	if err != nil {
		return nil, err
	}
	if err := r.hydrateAPIKeyRoles(ctx, []*types.APIKey{&updatedKey}); err != nil {
		return nil, err
	}
	return &updatedKey, nil
}

func (r *apiKeyRepository) RevokeAPIKey(ctx context.Context, id uint64) error {
	now := time.Now().UTC()
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.
			Model(&types.APIKey{}).
			Where("id = ? AND scope_type = ? AND revoked_at IS NULL", id, types.APIKeyScopeApplication).
			Updates(map[string]any{
				"revoked_at":           &now,
				"authorization_status": types.CredentialRevoked,
				"updated_at":           now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrAPIKeyNotFound
		}
		if err := tx.Where("api_key_id = ?", id).Delete(&types.APIKeyRole{}).Error; err != nil {
			return err
		}
		return tx.Where("key=?", types.IdentityMappingKey(id)).Delete(&types.SystemSetting{}).Error
	})
}

func (r *apiKeyRepository) RevokePlatformAPIKey(ctx context.Context, id uint64) error {
	now := time.Now().UTC()
	res := r.db.WithContext(ctx).
		Model(&types.APIKey{}).
		Where("id = ? AND scope_type = ? AND revoked_at IS NULL", id, types.APIKeyScopePlatform).
		Update("revoked_at", &now)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrAPIKeyNotFound
	}
	return nil
}

func (r *apiKeyRepository) UpdateAPIKeyLastUsed(ctx context.Context, id uint64, at time.Time) error {
	return r.db.WithContext(ctx).
		Model(&types.APIKey{}).
		Where("id = ? AND revoked_at IS NULL", id).
		Update("last_used_at", &at).Error
}
