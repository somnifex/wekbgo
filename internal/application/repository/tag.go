package repository

import (
	"context"
	"strings"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
)

// knowledgeTagRepository is a repository for knowledge tags
type knowledgeTagRepository struct {
	db *gorm.DB
}

// NewKnowledgeTagRepository creates a new tag repository.
func NewKnowledgeTagRepository(db *gorm.DB) interfaces.KnowledgeTagRepository {
	return &knowledgeTagRepository{db: db}
}

// Create creates a new knowledge tag
func (r *knowledgeTagRepository) Create(ctx context.Context, tag *types.KnowledgeTag) error {
	return r.db.WithContext(ctx).Create(tag).Error
}

// Update updates a knowledge tag
func (r *knowledgeTagRepository) Update(ctx context.Context, tag *types.KnowledgeTag) error {
	return r.db.WithContext(ctx).Save(tag).Error
}

// GetByID gets a knowledge tag by ID
func (r *knowledgeTagRepository) GetByID(ctx context.Context, id string) (*types.KnowledgeTag, error) {
	var tag types.KnowledgeTag
	if err := r.db.WithContext(ctx).
		Where("id = ?", id).
		First(&tag).Error; err != nil {
		return nil, err
	}
	return &tag, nil
}

// GetByIDs retrieves multiple tags by their IDs in a single query
func (r *knowledgeTagRepository) GetByIDs(ctx context.Context, ids []string) ([]*types.KnowledgeTag, error) {
	if len(ids) == 0 {
		return []*types.KnowledgeTag{}, nil
	}
	var tags []*types.KnowledgeTag
	if err := r.db.WithContext(ctx).
		Where("id IN (?)", ids).
		Find(&tags).Error; err != nil {
		return nil, err
	}
	return tags, nil
}

// GetBySeqID retrieves a tag by its seq_id
func (r *knowledgeTagRepository) GetBySeqID(ctx context.Context, seqID int64) (*types.KnowledgeTag, error) {
	var tag types.KnowledgeTag
	if err := r.db.WithContext(ctx).
		Where("seq_id = ?", seqID).
		First(&tag).Error; err != nil {
		return nil, err
	}
	return &tag, nil
}

// GetBySeqIDs retrieves multiple tags by their seq_ids in a single query
func (r *knowledgeTagRepository) GetBySeqIDs(ctx context.Context, seqIDs []int64) ([]*types.KnowledgeTag, error) {
	if len(seqIDs) == 0 {
		return []*types.KnowledgeTag{}, nil
	}
	var tags []*types.KnowledgeTag
	if err := r.db.WithContext(ctx).
		Where("seq_id IN (?)", seqIDs).
		Find(&tags).Error; err != nil {
		return nil, err
	}
	return tags, nil
}

// GetByName gets a knowledge tag by name
func (r *knowledgeTagRepository) GetByName(ctx context.Context, kbID string, name string) (*types.KnowledgeTag, error) {
	var tag types.KnowledgeTag
	if err := r.db.WithContext(ctx).
		Where("knowledge_base_id = ? AND name = ?", kbID, name).
		First(&tag).Error; err != nil {
		return nil, err
	}
	return &tag, nil
}

// ListByKB lists knowledge tags by knowledge base ID with pagination and optional keyword filtering.
func (r *knowledgeTagRepository) ListByKB(
	ctx context.Context,

	kbID string,
	page *types.Pagination,
	keyword string,
) ([]*types.KnowledgeTag, int64, error) {
	if page == nil {
		page = &types.Pagination{}
	}
	keyword = strings.TrimSpace(keyword)

	var total int64
	baseQuery := r.db.WithContext(ctx).Model(&types.KnowledgeTag{}).
		Where("knowledge_base_id = ?", kbID)
	if keyword != "" {
		escaped := escapeLikeKeyword(keyword)
		baseQuery = baseQuery.Where("name LIKE ? ESCAPE ?", "%"+escaped+"%", likeEscapeChar)
	}

	if err := baseQuery.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	dataQuery := r.db.WithContext(ctx).
		Where("knowledge_base_id = ?", kbID)
	if keyword != "" {
		escaped := escapeLikeKeyword(keyword)
		dataQuery = dataQuery.Where("name LIKE ? ESCAPE ?", "%"+escaped+"%", likeEscapeChar)
	}

	var tags []*types.KnowledgeTag
	if err := dataQuery.
		// seq_id tie-breaker keeps OFFSET pagination stable when sort_order and created_at collide.
		Order("sort_order ASC, created_at DESC, seq_id DESC").
		Offset(page.Offset()).
		Limit(page.Limit()).
		Find(&tags).Error; err != nil {
		return nil, 0, err
	}

	return tags, total, nil
}

// Delete deletes a knowledge tag
func (r *knowledgeTagRepository) Delete(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).
		Where("id = ?", id).
		Delete(&types.KnowledgeTag{}).Error
}

// CountReferences returns the number of knowledges and chunks that reference this tag
func (r *knowledgeTagRepository) CountReferences(
	ctx context.Context,

	kbID string,
	tagID string,
) (knowledgeCount int64, chunkCount int64, err error) {
	if err = r.db.WithContext(ctx).
		Table("knowledge_tag_relations AS ktr").
		Joins("JOIN knowledges AS k ON ktr.knowledge_id = k.id AND k.deleted_at IS NULL AND k.knowledge_base_id = ?", kbID).
		Where("ktr.tag_id = ?", tagID).
		Count(&knowledgeCount).Error; err != nil {
		return
	}
	if err = r.db.WithContext(ctx).
		Model(&types.Chunk{}).
		Where("knowledge_base_id = ? AND tag_id = ?", kbID, tagID).
		Count(&chunkCount).Error; err != nil {
		return
	}
	return
}

// tagCountResult is used to scan the result of batch count queries
type tagCountResult struct {
	TagID string `gorm:"column:tag_id"`
	Count int64  `gorm:"column:count"`
}

// BatchCountReferences returns the number of knowledges and chunks for multiple tags in a single query.
func (r *knowledgeTagRepository) BatchCountReferences(
	ctx context.Context,

	kbID string,
	tagIDs []string,
) (map[string]types.TagReferenceCounts, error) {
	result := make(map[string]types.TagReferenceCounts)
	if len(tagIDs) == 0 {
		return result, nil
	}

	// Initialize result with zero counts for all tagIDs
	for _, tagID := range tagIDs {
		result[tagID] = types.TagReferenceCounts{}
	}

	// Count knowledge references in a single query
	var knowledgeCounts []tagCountResult
	if err := r.db.WithContext(ctx).
		Table("knowledge_tag_relations AS ktr").
		Select("ktr.tag_id, COUNT(*) as count").
		Joins("JOIN knowledges AS k ON ktr.knowledge_id = k.id AND k.deleted_at IS NULL AND k.knowledge_base_id = ?", kbID).
		Where("ktr.tag_id IN (?)", tagIDs).
		Group("ktr.tag_id").
		Find(&knowledgeCounts).Error; err != nil {
		return nil, err
	}
	for _, kc := range knowledgeCounts {
		counts := result[kc.TagID]
		counts.KnowledgeCount = kc.Count
		result[kc.TagID] = counts
	}

	// Count chunk references in a single query
	var chunkCounts []tagCountResult
	if err := r.db.WithContext(ctx).
		Model(&types.Chunk{}).
		Select("tag_id, COUNT(*) as count").
		Where("knowledge_base_id = ? AND tag_id IN (?)", kbID, tagIDs).
		Group("tag_id").
		Find(&chunkCounts).Error; err != nil {
		return nil, err
	}
	for _, cc := range chunkCounts {
		counts := result[cc.TagID]
		counts.ChunkCount = cc.Count
		result[cc.TagID] = counts
	}

	return result, nil
}

// DeleteUnusedTags deletes tags that are not referenced by any knowledge or chunk.
// Returns the number of deleted tags.
func (r *knowledgeTagRepository) DeleteUnusedTags(ctx context.Context, kbID string) (int64, error) {
	// Delete tags that have no references in both knowledges and chunks tables (excluding soft-deleted records)
	result := r.db.WithContext(ctx).
		Where("knowledge_base_id = ?", kbID).
		Where("id NOT IN (SELECT DISTINCT ktr.tag_id FROM knowledge_tag_relations ktr JOIN knowledges k ON ktr.knowledge_id = k.id AND k.deleted_at IS NULL AND k.knowledge_base_id = ?)", kbID).
		Where("id NOT IN (SELECT DISTINCT tag_id FROM chunks WHERE knowledge_base_id = ? AND tag_id IS NOT NULL AND tag_id != '' AND deleted_at IS NULL)", kbID).
		Delete(&types.KnowledgeTag{})
	return result.RowsAffected, result.Error
}
