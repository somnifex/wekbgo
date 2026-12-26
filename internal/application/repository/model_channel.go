package repository

import (
	"context"
	"errors"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

type channelRepository struct{ db *gorm.DB }

func NewModelChannelRepository(db *gorm.DB) interfaces.ModelChannelRepository {
	return &channelRepository{db}
}
func (r *channelRepository) List(ctx context.Context, provider string) ([]types.ModelChannel, error) {
	rows := []types.ModelChannel{}
	q := r.db.WithContext(ctx).Select("model_channels.*, (SELECT count(*) FROM models WHERE channel_id=model_channels.id AND deleted_at IS NULL) AS model_count")
	if provider != "" {
		q = q.Where("provider = ?", provider)
	}
	err := q.Order("created_at,id").Find(&rows).Error
	return rows, err
}
func (r *channelRepository) Get(ctx context.Context, id string) (*types.ModelChannel, error) {
	c, err := findChannel(r.db.WithContext(ctx), id)
	if err != nil {
		return nil, err
	}
	if err := r.db.WithContext(ctx).Model(&types.Model{}).Where("channel_id = ?", c.ID).Count(&c.ModelCount).Error; err != nil {
		return nil, err
	}
	return c, nil
}

// Keep the lock local to the row lookup. PostgreSQL rejects FOR UPDATE on aggregates.
func findChannel(query *gorm.DB, id string) (*types.ModelChannel, error) {
	var c types.ModelChannel
	err := query.Where("id = ?", id).First(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.NewNotFoundError("model channel not found")
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}
func (r *channelRepository) ExistsByName(ctx context.Context, name, excludeID string) (bool, error) {
	var count int64
	q := r.db.WithContext(ctx).Model(&types.ModelChannel{}).Where("LOWER(name) = LOWER(?)", strings.TrimSpace(name))
	if excludeID != "" {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.Count(&count).Error
	return count > 0, err
}
func mapChannelDBError(err error) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "23505") || strings.Contains(msg, "unique constraint") || strings.Contains(msg, "duplicate key") || strings.Contains(msg, "idx_model_channels_name") {
		return apperrors.NewConflictError("channel name already exists")
	}
	return err
}
func (r *channelRepository) Create(ctx context.Context, c *types.ModelChannel) error {
	return mapChannelDBError(r.db.WithContext(ctx).Create(c).Error)
}
func (r *channelRepository) Update(ctx context.Context, c *types.ModelChannel) error {
	return mapChannelDBError(r.db.WithContext(ctx).Model(c).Select("*").Updates(c).Error)
}
func (r *channelRepository) Delete(ctx context.Context, id string) error {
	if err := r.db.WithContext(ctx).Model(&types.ModelChannel{}).Where("id = ?", id).Update("secrets", "").Error; err != nil {
		return err
	}
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&types.ModelChannel{}).Error
}

// Serialize membership changes with channel deletion and configuration updates.
func (r *channelRepository) WithLock(ctx context.Context, id string, fn func(*types.ModelChannel, interfaces.ModelChannelRepository, interfaces.ModelRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		c, err := findChannel(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		return fn(c, NewModelChannelRepository(tx), NewModelRepository(tx))
	})
}
