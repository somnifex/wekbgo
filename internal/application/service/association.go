package service

import (
	"context"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"strings"
	"time"
)

func (s *knowledgeBaseService) Association(ctx context.Context, kb, op, id string, in types.AssociationRequest) (any, error) {
	if !access.AllowAssociation(ctx, kb, policy.KBView) {
		return nil, associationDenied()
	}
	db := s.db.WithContext(ctx)
	switch op {
	case "confirm", "reject", "candidates":
		if !access.AllowAssociation(ctx, kb, policy.GraphEntityManage, policy.SearchExecute) {
			return nil, associationDenied()
		}
		return s.associationCandidates(ctx, kb, op, id, in.Cursor)
	case "retry_documents":
		if !access.AllowAssociation(ctx, kb, policy.TaskRetry) {
			return nil, associationDenied()
		}
		in.Operation = op
		return s.startAssociation(ctx, kb, in)
	case "create":
		return s.startAssociation(ctx, kb, in)
	}
	if !access.AllowAssociation(ctx, kb, policy.TaskView) {
		return nil, associationDenied()
	}
	if op == "status" {
		return s.associationStatus(ctx, kb)
	}
	if op == "list" {
		q := db.Where("kb=?", kb)
		if !access.AllowAssociation(ctx, kb, policy.ContentView) {
			q = q.Where("targets='graph'")
		}
		if !access.AllowAssociation(ctx, kb, policy.SearchExecute, policy.GraphEntityManage) {
			q = q.Where("targets='wiki'")
		}
		if !access.AllowAssociation(ctx, kb, policy.SearchExecute) {
			q = q.Where("mode<>'index'")
		}
		if in.Cursor != "" {
			var anchor types.AssociationRun
			if err := db.Where("kb=? AND id=?", kb, in.Cursor).Take(&anchor).Error; err != nil || !access.AssociationAllowed(ctx, anchor, false) {
				return nil, apperrors.NewBadRequestError("invalid cursor")
			}
			q = q.Where("created<? OR (created=? AND id<?)", anchor.Created, anchor.Created, anchor.ID)
		}
		runs := []types.AssociationRun{}
		if err := q.Order("created DESC,id DESC").Limit(21).Find(&runs).Error; err != nil {
			return nil, err
		}
		next := ""
		if len(runs) > 20 {
			runs = runs[:20]
			next = runs[19].ID
		}
		return map[string]any{"runs": runs, "next": next}, nil
	}
	var run types.AssociationRun
	if err := db.Where("kb=? AND id=?", kb, id).Take(&run).Error; err != nil || !access.AssociationAllowed(ctx, run, false) {
		return nil, apperrors.NewNotFoundError("build unavailable")
	}
	switch op {
	case "get":
		return run, nil
	case "items":
		type detail struct {
			types.AssociationRunItem
			Title string `json:"title,omitempty"`
		}
		rows := []detail{}
		query := db.Table("association_run_items AS i").Select("i.*,coalesce(nullif(k.title,''),k.file_name,p.title,'') AS title").
			Joins("LEFT JOIN knowledges k ON i.object_type='document' AND k.id=i.object_id AND k.knowledge_base_id=? AND k.deleted_at IS NULL AND NOT k.version_stage AND k.enable_status='enabled'", kb).
			Joins("LEFT JOIN wiki_pages p ON p.knowledge_base_id=? AND p.deleted_at IS NULL AND ((i.object_type='page' AND p.id=i.object_id) OR (i.object_type='slug' AND p.slug=i.object_id)) AND NOT EXISTS (SELECT 1 FROM association_dependencies dep WHERE dep.page_id=p.id AND dep.stale)", kb)
		if err := query.Where("i.run_id=? AND i.id>? AND i.state<>'snapshot'", id, in.Cursor).Order("i.id").Limit(51).Scan(&rows).Error; err != nil {
			return nil, err
		}
		next := ""
		if len(rows) > 50 {
			rows = rows[:50]
			next = rows[49].ID
		}
		return map[string]any{"items": rows, "next": next}, nil
	case "cancel":
		if !access.AllowAssociation(ctx, kb, policy.TaskCancel) {
			return nil, associationDenied()
		}
		if err := db.Model(&run).Where("state IN ('pending','running')").Updates(map[string]any{"state": gorm.Expr("CASE WHEN state='running' THEN 'canceling' ELSE 'canceled' END"), "completed": gorm.Expr("CASE WHEN state='pending' THEN CAST(? AS bigint) ELSE 0 END", time.Now().UnixMilli())}).Error; err != nil {
			return nil, err
		}
		err := db.Where("id=? AND kb=?", id, kb).Take(&run).Error
		return run, err
	case "retry":
		if !access.AllowAssociation(ctx, kb, policy.TaskRetry) {
			return nil, associationDenied()
		}
		if run.State != "partial" && run.State != "failed" && run.State != "permission_revoked" {
			return nil, apperrors.NewConflictError("no failed items")
		}
		return s.startAssociation(ctx, kb, types.AssociationRequest{Mode: run.Mode, Targets: strings.Split(run.Targets, ","), Key: in.Key, ParentID: id})
	}
	return nil, apperrors.NewBadRequestError("unknown association operation")
}
func (s *knowledgeBaseService) associationStatus(ctx context.Context, id string) (any, error) {
	db := s.db.WithContext(ctx)
	var kb types.KnowledgeBase
	if err := db.Where("id=?", id).Take(&kb).Error; err != nil {
		return nil, apperrors.NewNotFoundError("knowledge base unavailable")
	}
	status := map[string]any{"wiki_enabled": kb.IsWikiEnabled(), "graph_enabled": s.associationGraphAvailable(&kb), "embedding_configured": kb.EmbeddingModelID != ""}
	var blocked int64
	if err := db.Table("association_legacy_ops").Where("kb=? AND disposition='blocked'", id).Count(&blocked).Error; err != nil {
		return nil, err
	}
	status["migration_blocked"] = blocked > 0
	var kinds []string
	permitted := false
	pendingCount := func(kinds []string) (int64, error) {
		var n int64
		err := db.Raw(`SELECT count(*) FROM (SELECT object_id FROM association_changes WHERE kb=? AND kind IN ? AND object_id<>''
 UNION SELECT id FROM knowledges WHERE knowledge_base_id=? AND NOT version_stage AND deleted_at IS NULL AND enable_status='enabled' AND EXISTS(SELECT 1 FROM association_changes WHERE kb=? AND kind IN ? AND object_id='')) pending`, id, kinds, id, id, kinds).Scan(&n).Error
		return n, err
	}
	for _, kind := range []string{"wiki", "graph", "index"} {
		target := kind
		mode := "incremental"
		if kind == "index" {
			target = "wiki"
			mode = "index"
		}
		r := types.AssociationRun{KB: id, Mode: mode, Targets: target}
		status["can_"+kind] = access.AssociationAllowed(ctx, r, true)
		if !access.AssociationAllowed(ctx, r, false) {
			continue
		}
		permitted = true
		if (kind == "graph" && !s.associationGraphAvailable(&kb)) || (kind != "graph" && !kb.IsWikiEnabled()) {
			continue
		}
		if kind == "index" {
			var n int64
			if err := db.Raw(`SELECT count(*) FROM wiki_pages p WHERE knowledge_base_id=? AND deleted_at IS NULL AND status='published' AND p.page_type<>'index' AND NOT EXISTS(SELECT 1 FROM association_dependencies d WHERE d.kb=p.knowledge_base_id AND d.page_id=p.id AND d.stale) AND NOT EXISTS(SELECT 1 FROM wiki_retrieval_vectors v WHERE v.page_id=p.id AND v.kb=p.knowledge_base_id)`, id).Scan(&n).Error; err != nil {
				return nil, err
			}
			status["missing_vectors"] = n
			continue
		}
		kinds = append(kinds, kind)
		n, err := pendingCount([]string{kind})
		if err != nil {
			return nil, err
		}
		status[kind+"_pending"] = n
		if kind == "graph" {
			if err := db.Table("graph_entity_candidates").Where("kb=? AND state='pending'", id).Count(&n).Error; err != nil {
				return nil, err
			}
			status["pending_candidates"] = n
			if err := db.Raw(`SELECT count(*) FROM knowledges k WHERE knowledge_base_id=? AND deleted_at IS NULL AND NOT version_stage AND enable_status='enabled' AND (NOT EXISTS(SELECT 1 FROM graph_build_chunks g WHERE g.doc=k.id AND g.kb=k.knowledge_base_id) OR EXISTS(SELECT 1 FROM graph_build_chunks g WHERE g.doc=k.id AND g.kb=k.knowledge_base_id AND NOT g.done))`, id).Scan(&n).Error; err != nil {
				return nil, err
			}
			status["blocked_graph"] = n
		}
	}
	if !permitted {
		return nil, associationDenied()
	}
	pending, err := pendingCount(kinds)
	if err != nil {
		return nil, err
	}
	status["pending_files"] = pending
	history, err := s.Association(ctx, id, "list", "", types.AssociationRequest{})
	if err != nil {
		return nil, err
	}
	for _, r := range history.(map[string]any)["runs"].([]types.AssociationRun) {
		if r.Active() {
			status["current"] = r
		} else if r.Completed > 0 {
			status["last_completed"] = r.Completed
			break
		}
	}
	return status, nil
}
