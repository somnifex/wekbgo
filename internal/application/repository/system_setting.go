package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/somnifex/wekbgo/internal/utils"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type systemSettingRepository struct {
	db *gorm.DB
}

// NewSystemSettingRepository wires the repo into the dig container.
// Receives the shared *gorm.DB; no other deps.
func NewSystemSettingRepository(db *gorm.DB) interfaces.SystemSettingRepository {
	return &systemSettingRepository{db: db}
}

// Get fetches a system setting by key. Returns (nil, nil) when the row
// does not exist — the resolver service treats "missing" as "fall back
// to ENV / default", so a 404 here is a normal control-flow signal,
// not an error. Real DB errors (connection lost, etc.) surface up.
func (r *systemSettingRepository) Get(ctx context.Context, key string) (*types.SystemSetting, error) {
	var s types.SystemSetting
	err := r.db.WithContext(ctx).Where("key = ?", key).First(&s).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if s.ValueType == "object" && s.IsSecret {
		var encrypted string
		if err := json.Unmarshal(s.Value, &encrypted); err != nil {
			return nil, err
		}
		plain, err := utils.DecryptAESGCM(encrypted, utils.GetAESKey())
		if err != nil {
			return nil, err
		}
		s.Value = types.JSON(plain)
	}
	return &s, nil
}

// List returns every system_settings row, ordered by category then key
// for stable management-UI rendering. No pagination — see type comment.
func (r *systemSettingRepository) List(ctx context.Context) ([]*types.SystemSetting, error) {
	var rows []*types.SystemSetting
	err := r.db.WithContext(ctx).Where("value_type <> ?", "object").Order("category ASC, key ASC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// Upsert writes the row keyed by Key. We use ON CONFLICT (key) DO UPDATE
// rather than the naive Save() because (a) the natural key is `key`, not
// `id`, and (b) the seeded migration row already has an id; a Save with
// id=0 would re-insert and trip the UNIQUE constraint. Updating only
// the mutable columns prevents the migration's seeded id/created_at
// from being overwritten.
func (r *systemSettingRepository) Upsert(ctx context.Context, s *types.SystemSetting) error {
	if s.ValueType == "object" && s.IsSecret {
		key := utils.GetAESKey()
		if len(key) == 0 {
			return errors.New("SYSTEM_AES_KEY is required")
		}
		encrypted, err := utils.EncryptAESGCM(string(s.Value), key)
		if err != nil {
			return err
		}
		value, err := json.Marshal(encrypted)
		if err != nil {
			return err
		}
		copyRow := *s
		copyRow.Value = value
		s = &copyRow
	}
	save := func(db *gorm.DB) error {
		return db.
			Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "key"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"value",
					"value_type",
					"category",
					"description",
					"is_secret",
					"requires_restart",
					"last_modified_by",
					"updated_at",
				}),
			}).
			Create(s).Error
	}
	db := r.db.WithContext(ctx)
	const prefix = "integrations.identity."
	if !strings.HasPrefix(s.Key, prefix) {
		return save(db)
	}
	id, err := strconv.ParseUint(strings.TrimPrefix(s.Key, prefix), 10, 64)
	if err != nil || id == 0 || !s.IsSecret {
		return ErrAPIKeyNotFound
	}
	// 与撤销按同一顺序锁定密钥，防止撤销后重新写回映射。
	return db.Transaction(func(tx *gorm.DB) error {
		var key types.APIKey
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id=? AND scope_type=? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at>CURRENT_TIMESTAMP)", id, types.APIKeyScopeApplication).Take(&key).Error; err != nil {
			return err
		}
		return save(tx)
	})
}

// Delete removes the row by key. The boolean return indicates whether
// a row was actually deleted, so the service layer can audit only real
// deletions (vs the idempotent no-op when the key was already absent).
// gorm's RowsAffected is 0 for "no match" — we keep that as (false, nil)
// rather than translating to gorm.ErrRecordNotFound so the caller's
// happy path is a single nil check on err.
func (r *systemSettingRepository) Delete(ctx context.Context, key string) (bool, error) {
	res := r.db.WithContext(ctx).Where("key = ?", key).Delete(&types.SystemSetting{})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}
