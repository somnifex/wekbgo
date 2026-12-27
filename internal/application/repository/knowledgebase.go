package repository

import (
	"context"
	"errors"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrKnowledgeBaseNotFound = errors.New("knowledge base not found")

// knowledgeBaseRepository implements the KnowledgeBaseRepository interface
type knowledgeBaseRepository struct {
	db *gorm.DB
}

// NewKnowledgeBaseRepository creates a new knowledge base repository
func NewKnowledgeBaseRepository(db *gorm.DB) interfaces.KnowledgeBaseRepository {
	return &knowledgeBaseRepository{db: db}
}

type copySourceKey struct{}

// WithCopySource 只在复制新库时设置。创建库和初始化权限在一个事务内完成。
func WithCopySource(ctx context.Context, source string) context.Context {
	return context.WithValue(ctx, copySourceKey{}, source)
}

// CreateKnowledgeBase 在同一事务中创建知识库及默认授权，不复制源库成员或外部授权。
func (r *knowledgeBaseRepository) CreateKnowledgeBase(ctx context.Context, kb *types.KnowledgeBase) error {
	db := r.db.WithContext(ctx)
	source, _ := ctx.Value(copySourceKey{}).(string)
	return db.Transaction(func(tx *gorm.DB) error {
		if source != "" {
			var original types.KnowledgeBase
			if err := tx.Select("id").Clauses(clause.Locking{Strength: "SHARE"}).Where("id=?", source).First(&original).Error; err != nil {
				return err
			}
		}
		// 同一事务内复验建库凭据和责任人。锁顺序与账号注销、凭据更新一致。
		ownerID, _ := types.UserIDFromContext(ctx)
		scope, machine := access.CreationScope(ctx)
		if machine {
			if scope.IsPlatform() || scope.KeyID == 0 || !scope.HasCapability(types.APIKeyCapabilityManageKnowledgeBases) {
				return errors.New("missing creation capability")
			}
			var key types.APIKey
			if err := tx.Select("owner_id, holder_user_id, holder_type, holder_id, authorization_status").Where("id=?", scope.KeyID).Take(&key).Error; err != nil {
				return err
			}
			if key.HolderType == types.HolderTypeServiceAccount {
				return errors.New("service account key cannot own knowledge base")
			}
			if key.HolderID != nil && *key.HolderID != "" {
				ownerID = *key.HolderID
			} else if key.HolderUserID != nil && *key.HolderUserID != "" {
				ownerID = *key.HolderUserID
			} else {
				ownerID = key.OwnerID
			}
		}
		if ownerID == "" || types.IsSyntheticUserID(ownerID) {
			return errors.New("missing knowledge base owner")
		}
		if err := tx.Select("id").Clauses(clause.Locking{Strength: "SHARE"}).Where("id=? AND is_active", ownerID).Take(&types.User{}).Error; err != nil {
			return err
		}
		kb.CreatorID = ownerID
		if machine {
			var key types.APIKey
			if err := tx.Select("capabilities, authorization_status").Clauses(clause.Locking{Strength: "SHARE"}).Where("id=? AND scope_type=? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at>?)", scope.KeyID, types.APIKeyScopeApplication, time.Now()).Take(&key).Error; err != nil {
				return err
			}
			if key.AuthorizationStatus != types.CredentialRoleBound || !(types.APIKeyScope{Capabilities: key.Capabilities}).HasCapability(types.APIKeyCapabilityManageKnowledgeBases) {
				return errors.New("creation permission withdrawn")
			}
			kb.CreatorID = ""
		}
		if err := tx.Create(kb).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO kb_permissions(kb_id,revision,visibility,published) VALUES (?,1,'restricted',false)`, kb.ID).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO kb_owners(kb_id,user_id,granted_by) VALUES (?,?,?)`, kb.ID, ownerID, ownerID).Error
	})
}

func (r *knowledgeBaseRepository) GetKnowledgeBaseByID(ctx context.Context, id string) (*types.KnowledgeBase, error) {
	var kb types.KnowledgeBase
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&kb).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrKnowledgeBaseNotFound
		}
		return nil, err
	}
	return &kb, nil
}

// GetKnowledgeBaseByIDs gets knowledge bases by multiple ids
func (r *knowledgeBaseRepository) GetKnowledgeBaseByIDs(ctx context.Context, ids []string) ([]*types.KnowledgeBase, error) {
	if len(ids) == 0 {
		return []*types.KnowledgeBase{}, nil
	}
	var kbs []*types.KnowledgeBase
	if err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&kbs).Error; err != nil {
		return nil, err
	}
	return kbs, nil
}

func (r *knowledgeBaseRepository) ListKnowledgeBases(
	ctx context.Context,
) ([]*types.KnowledgeBase, error) {
	var kbs []*types.KnowledgeBase
	if err := r.db.WithContext(ctx).Where("is_temporary = ?", false).
		Order("created_at DESC").Find(&kbs).Error; err != nil {
		return nil, err
	}
	return kbs, nil
}

// userKBPinRow mirrors the user_kb_pins table. Kept local to the
// repository because it never escapes the package; callers see the
// higher-level map[kb_id]pinned_at returned by ListUserKBPinIDs.
type userKBPinRow struct {
	UserID   string    `gorm:"column:user_id"`
	KBID     string    `gorm:"column:kb_id"`
	PinnedAt time.Time `gorm:"column:pinned_at"`
}

func (userKBPinRow) TableName() string { return "user_kb_pins" }

func (r *knowledgeBaseRepository) SetUserKBPin(
	ctx context.Context, userID string, kbID string, pinned bool,
) (*time.Time, error) {
	if userID == "" {
		return nil, errors.New("user_kb_pins: empty user_id")
	}
	if !pinned {
		err := r.db.WithContext(ctx).
			Where("user_id = ? AND kb_id = ?", userID, kbID).
			Delete(&userKBPinRow{}).Error
		if err != nil {
			return nil, err
		}
		return nil, nil
	}

	// Upsert with idempotent INSERT … ON CONFLICT DO NOTHING. We then
	// SELECT to learn whether an existing row's pinned_at survived (so
	// repeated calls return a stable timestamp instead of bumping it).
	row := userKBPinRow{

		UserID:   userID,
		KBID:     kbID,
		PinnedAt: time.Now(),
	}
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND kb_id = ?", userID, kbID).
		Attrs(userKBPinRow{PinnedAt: row.PinnedAt}).
		FirstOrCreate(&row).Error; err != nil {
		return nil, err
	}
	pa := row.PinnedAt
	return &pa, nil
}

func (r *knowledgeBaseRepository) ListUserKBPinIDs(
	ctx context.Context, userID string,
) (map[string]time.Time, error) {
	out := make(map[string]time.Time)
	if userID == "" {
		return out, nil
	}
	var rows []userKBPinRow
	if err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.KBID] = row.PinnedAt
	}
	return out, nil
}

// UpdateKnowledgeBase updates a knowledge base
func (r *knowledgeBaseRepository) UpdateKnowledgeBase(ctx context.Context, kb *types.KnowledgeBase) error {
	if kb.ID == "" {
		return ErrKnowledgeBaseNotFound
	}
	// 所有配置在同一条 UPDATE 中提交。并发删除后不允许 Save 回退成 INSERT，
	// 也不覆盖由异步任务独立维护的画像。
	omit := []string{"ID", "CreatorID", "CreatedAt", "DeletedAt", "GeneratedProfile", "VectorStoreID"}
	if !kb.UpdateThresholdDirty {
		omit = append(omit, "UpdateThreshold")
	}
	result := r.db.WithContext(ctx).Model(kb).Select("*").Omit(omit...).Updates(kb)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrKnowledgeBaseNotFound
	}
	return nil
}

// UpdateKnowledgeBaseGeneratedProfile writes the generated_profile column
// only. The rest of the row is left untouched so a settings save that lands
// while a profile is being generated is not overwritten by the worker.
func (r *knowledgeBaseRepository) UpdateKnowledgeBaseGeneratedProfile(
	ctx context.Context, id string, profile *types.KnowledgeBaseProfile,
) error {
	if id == "" {
		return errors.New("knowledge base ID cannot be empty")
	}
	var value interface{}
	if profile != nil {
		value = *profile
	}
	return r.db.WithContext(ctx).Model(&types.KnowledgeBase{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"generated_profile": value,
			"updated_at":        time.Now(),
		}).Error
}

// DeleteKnowledgeBase deletes a knowledge base
func (r *knowledgeBaseRepository) DeleteKnowledgeBase(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&types.KnowledgeBase{}).Error
}

func (r *knowledgeBaseRepository) CountByVectorStoreID(
	ctx context.Context, db *gorm.DB, storeID string,
) (int64, error) {
	if db == nil {
		db = r.db
	}
	var count int64
	err := db.WithContext(ctx).
		Model(&types.KnowledgeBase{}).
		Where("vector_store_id = ?", storeID).
		Count(&count).Error
	return count, err
}

// CountByModelID counts active knowledge bases that reference modelID in any
// model-binding column (scalar fields or JSON config blobs).
func (r *knowledgeBaseRepository) CountByModelID(
	ctx context.Context, modelID string,
) (int64, error) {
	var count int64
	query := r.db.WithContext(ctx).
		Model(&types.KnowledgeBase{})
	query = scopeKnowledgeBasesByModelID(query, modelID)
	err := query.Count(&count).Error
	return count, err
}

// ListModelUsages returns active knowledge bases that reference modelID. It
// selects only the columns needed to identify the resource and its bindings;
// GORM's default scope excludes soft-deleted rows.
func (r *knowledgeBaseRepository) ListModelUsages(
	ctx context.Context, modelID string,
) ([]types.ModelUsageResource, error) {
	rows := make([]*types.KnowledgeBase, 0)
	query := r.db.WithContext(ctx).
		Model(&types.KnowledgeBase{}).
		Select(
			"id", "name", "embedding_model_id", "summary_model_id",
			"image_processing_config", "vlm_config", "asr_config", "wiki_config", "auto_tag_config",
			"question_generation_config",
		)
	query = scopeKnowledgeBasesByModelID(query, modelID)
	if err := query.Order("name ASC, id ASC").Limit(types.ModelUsageListLimit).Find(&rows).Error; err != nil {
		return nil, err
	}

	usages := make([]types.ModelUsageResource, 0, len(rows))
	for _, row := range rows {
		bindings := knowledgeBaseModelUsageBindings(row, modelID)
		if len(bindings) == 0 {
			continue
		}
		usages = append(usages, types.ModelUsageResource{
			ID:       row.ID,
			Name:     row.Name,
			Bindings: bindings,
		})
	}
	return usages, nil
}
