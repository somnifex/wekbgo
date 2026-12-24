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
		return tx.Create(key).Error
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
	return keys, err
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
				"expires_at":         update.ExpiresAt,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrAPIKeyNotFound
		}
		return tx.Where("id=?", id).First(&updatedKey).Error
	})
	if err != nil {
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
			Update("revoked_at", &now)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrAPIKeyNotFound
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
