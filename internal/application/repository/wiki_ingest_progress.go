package repository

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

// WikiTransaction uses the queue connection for the complete operation.
func (r *taskPendingOpsRepository) WikiTransaction(ctx context.Context, fn func(*gorm.DB) error) error {
	return r.db.WithContext(ctx).Transaction(fn)
}

// WikiPageCommit allows the ingest worker to check its claims and acknowledge
// every participating document inside the existing revision transaction.
type WikiPageCommit struct {
	Before func(*gorm.DB) error
	After  func(*gorm.DB, *types.WikiPage) error
}
type wikiCommitKey struct{}

func WithWikiPageCommit(ctx context.Context, hooks WikiPageCommit) context.Context {
	return context.WithValue(ctx, wikiCommitKey{}, hooks)
}
func wikiPageTransaction(tx *gorm.DB, page *types.WikiPage, write func(*gorm.DB) error) error {
	ctx := tx.Statement.Context
	hooks, _ := ctx.Value(wikiCommitKey{}).(WikiPageCommit)
	return tx.Transaction(func(db *gorm.DB) error {
		if hooks.Before != nil {
			if err := hooks.Before(db); err != nil {
				return err
			}
		}
		if err := write(db); err != nil {
			return err
		}
		if changes, ok := ctx.Value(wikiContributionKey{}).([]types.WikiPageContribution); ok {
			if err := applyWikiContributions(db, page, changes); err != nil {
				return err
			}
		}
		if hooks.After != nil {
			if err := hooks.After(db, page); err != nil {
				return err
			}
		}
		return ctx.Err()
	})
}

func (r *wikiPageRepository) WriteContributions(
	ctx context.Context, page *types.WikiPage, changes []types.WikiPageContribution, exists bool,
) error {
	if exists {
		if _, guarded := types.WikiPageWriteSnapshotFromContext(ctx); !guarded {
			ctx = types.WithWikiPageWriteSnapshot(ctx, page)
		}
	}
	previousVersion := page.ContributionVersion
	previousRefs := append(types.StringArray(nil), page.ChunkRefs...)
	ctx = WithWikiContributions(ctx, changes)
	hooks, _ := ctx.Value(wikiCommitKey{}).(WikiPageCommit)
	originalBefore, originalAfter := hooks.Before, hooks.After
	hooks.Before = func(tx *gorm.DB) error {
		if exists {
			if err := checkWikiPageWriteSnapshot(tx, page); err != nil {
				return err
			}
		} else if err := assertWikiKnowledgeBaseActive(tx, page); err != nil {
			return err
		}
		if originalBefore != nil {
			return originalBefore(tx)
		}
		return nil
	}
	hooks.After = func(tx *gorm.DB, committed *types.WikiPage) error {
		if originalAfter != nil {
			return originalAfter(tx, committed)
		}
		return nil
	}
	ctx = WithWikiPageCommit(ctx, hooks)
	err := wikiPageTransaction(r.db.WithContext(ctx), page, func(tx *gorm.DB) error {
		if !exists {
			if err := tx.Create(page).Error; err != nil {
				return err
			}
		}
		if err := updateWikiPageMeta(tx, page); err != nil {
			return err
		}
		return tx.Model(&types.WikiPage{}).Where("id=? AND knowledge_base_id=?", page.ID, page.KnowledgeBaseID).
			Updates(map[string]any{"title": page.Title, "page_type": page.PageType}).Error
	})
	if err != nil {
		page.ContributionVersion = previousVersion
		page.ChunkRefs = previousRefs
	}
	if err != nil && isWikiPageUniqueViolation(err) {
		return ErrWikiPageConflict
	}
	return err
}

// ReleaseWikiSlot only decrements the counter of the corresponding parse run.
func ReleaseWikiSlot(tx *gorm.DB, kb, id string, attempt int) error {
	var doc types.Knowledge
	err := tx.Model(&doc).Select("id").Where("id=? AND knowledge_base_id=?", id, kb).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&doc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if attempt > 0 {
		var latest int
		if err := tx.Model(&types.KnowledgeProcessingSpan{}).Where("knowledge_id=?", id).Select("coalesce(max(attempt),0)").Scan(&latest).Error; err != nil {
			return err
		}
		if latest > attempt {
			return nil
		}
	}
	_, err = finalizeSubtask(tx, id)
	return err
}

// PersistWikiResult retains retryable state independently of the queue's FKs.
func PersistWikiResult(tx *gorm.DB, plan types.WikiIngestPlan, status, reason string, failures int) error {
	snap := types.WikiRecoverySnapshot{Plan: plan}
	if err := tx.Where("pending_op_id=?", plan.PendingOpID).Order("slug").Find(&snap.Pages).Error; err != nil {
		return err
	}
	result := types.WikiIngestResult{KnowledgeBaseID: plan.KnowledgeBaseID, KnowledgeID: plan.KnowledgeID, SourceAttempt: plan.SourceAttempt, SourceRevision: plan.SourceRevision, WikiStatus: status, Attempts: plan.Attempts, ModelCalls: plan.ModelCalls, ReportedCalls: plan.ReportedCalls, Tokens: plan.Tokens, FailCount: failures, LastError: reason, UpdatedAt: time.Now().UTC(), PagesTotal: len(snap.Pages)}
	handedOff := 0
	for _, p := range snap.Pages {
		result.PageRetries += max(0, p.Attempts-1)
		if p.Applied || p.HandedOff {
			result.PagesDone++
		}
		if p.HandedOff {
			handedOff++
		}
		if p.Applied && status == "failed" {
			result.WikiStatus = "partial"
		}
	}
	if status == "completed" && handedOff != result.PagesTotal {
		return errors.New("wiki: incomplete page receipts")
	}
	if status == "failed" {
		if err := tx.Where("pending_op_id=?", plan.PendingOpID).Find(&snap.Steps).Error; err != nil {
			return err
		}
		body, err := json.Marshal(snap)
		if err != nil {
			return err
		}
		result.Snapshot = string(body)
	}
	return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&result).Error
}

type wikiContributionKey struct{}

func WithWikiContributions(ctx context.Context, rows []types.WikiPageContribution) context.Context {
	return context.WithValue(ctx, wikiContributionKey{}, rows)
}
func applyWikiContributions(tx *gorm.DB, page *types.WikiPage, changes []types.WikiPageContribution) error {
	var previous []types.WikiPageContribution
	if err := tx.Where("knowledge_base_id=? AND page_id=?", page.KnowledgeBaseID, page.ID).Find(&previous).Error; err != nil {
		return err
	}
	owned := make(map[string]struct{})
	for _, contribution := range previous {
		for _, ref := range contribution.ChunkRefs {
			owned[ref] = struct{}{}
		}
	}
	legacy := make(types.StringArray, 0, len(page.ChunkRefs))
	changedSources := make(map[string]bool, len(changes))
	for _, change := range changes {
		changedSources[change.KnowledgeID] = true
	}
	var chunks []struct {
		ID          string
		KnowledgeID string
	}
	if len(page.ChunkRefs) > 0 {
		if err := tx.Model(&types.Chunk{}).Select("id, knowledge_id").
			Where("knowledge_base_id=? AND id IN ?", page.KnowledgeBaseID, []string(page.ChunkRefs)).Find(&chunks).Error; err != nil {
			return err
		}
	}
	for _, chunk := range chunks {
		if changedSources[chunk.KnowledgeID] {
			owned[chunk.ID] = struct{}{}
		}
	}
	for _, ref := range page.ChunkRefs {
		if _, ok := owned[ref]; !ok {
			legacy = append(legacy, ref)
		}
	}

	for _, c := range changes {
		c.PageID = page.ID
		c.KnowledgeBaseID = page.KnowledgeBaseID
		c.UpdatedAt = time.Now().UTC()
		if c.KnowledgeID == "" {
			return errors.New("wiki: missing contribution source")
		}
		if c.Content == "" {
			if err := tx.Where("knowledge_base_id=? AND page_id=? AND knowledge_id=?", page.KnowledgeBaseID, page.ID, c.KnowledgeID).Delete(&types.WikiPageContribution{}).Error; err != nil {
				return err
			}
		} else if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&c).Error; err != nil {
			return err
		}
	}
	res := tx.Model(&types.WikiPage{}).Where("knowledge_base_id=? AND id=? AND version=? AND contribution_version=?", page.KnowledgeBaseID, page.ID, page.Version, page.ContributionVersion).UpdateColumn("contribution_version", gorm.Expr("contribution_version+1"))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrWikiPageConflict
	}
	page.ContributionVersion++
	return rebuildWikiPageChunkRefs(tx, page, legacy)
}

func rebuildWikiPageChunkRefs(tx *gorm.DB, page *types.WikiPage, legacy types.StringArray) error {
	var contributions []types.WikiPageContribution
	if err := tx.Where("knowledge_base_id=? AND page_id=?", page.KnowledgeBaseID, page.ID).
		Order("knowledge_id").Find(&contributions).Error; err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(legacy))
	refs := make(types.StringArray, 0, len(legacy))
	appendRef := func(ref string) {
		if ref == "" {
			return
		}
		if _, ok := seen[ref]; ok {
			return
		}
		seen[ref] = struct{}{}
		refs = append(refs, ref)
	}
	for _, ref := range legacy {
		appendRef(ref)
	}
	for _, contribution := range contributions {
		for _, ref := range contribution.ChunkRefs {
			appendRef(ref)
		}
	}
	page.ChunkRefs = refs
	return tx.Model(&types.WikiPage{}).Where(
		"knowledge_base_id=? AND id=? AND contribution_version=?", page.KnowledgeBaseID, page.ID, page.ContributionVersion).
		UpdateColumn("chunk_refs", page.ChunkRefs).Error
}

func (r *wikiPageRepository) LoadContributions(ctx context.Context, page *types.WikiPage) error {
	page.Contributions = nil
	if page.ContributionVersion == 0 {
		return nil
	}
	var ids []string
	for _, ref := range page.SourceRefs {
		if id, _ := types.ParseWikiSourceRef(ref); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Table("wiki_page_contributions c").Select("c.*").Joins("JOIN knowledges k ON k.id=c.knowledge_id AND k.knowledge_base_id=c.knowledge_base_id AND k.deleted_at IS NULL AND NOT k.version_stage AND k.enable_status='enabled'").Where("c.knowledge_base_id=? AND c.page_id=? AND c.knowledge_id IN ?", page.KnowledgeBaseID, page.ID, ids).Order("c.knowledge_id").Scan(&page.Contributions).Error
}
func (r *wikiPageRepository) DeleteWikiSnapshot(ctx context.Context, page *types.WikiPage) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := checkWikiPageWriteSnapshot(tx.WithContext(types.WithWikiPageWriteSnapshot(ctx, page)), page); err != nil {
			return err
		}
		res := tx.Where("knowledge_base_id=? AND id=? AND version=? AND contribution_version=?", page.KnowledgeBaseID, page.ID, page.Version, page.ContributionVersion).Delete(&types.WikiPage{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrWikiPageConflict
		}
		if page.ContributionVersion > 0 {
			if err := tx.Where("page_id=?", page.ID).Delete(&types.WikiPageContribution{}).Error; err != nil {
				return err
			}
		}
		links := NewWikiPageRepository(tx)
		for _, target := range page.OutLinks {
			if err := links.RemoveInLink(ctx, page.KnowledgeBaseID, target, page.Slug); err != nil {
				return err
			}
		}
		return nil
	})
}
