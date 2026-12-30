package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/somnifex/wekbgo/internal/application/access"

	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"os"
	"strings"
	"time"
)

func associationHash(fields ...any) string {
	b, _ := json.Marshal(fields)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func associationConfig(kb *types.KnowledgeBase, r types.AssociationRun) string {
	var fields []any
	if r.Has("wiki") {
		fields = append(fields, kb.IsWikiEnabled(), kb.EmbeddingModelID)
		if r.Mode != "index" {
			fields = append(fields, kb.SummaryModelID, kb.WikiConfig)
		}
	}
	if r.Has("graph") {
		fields = append(fields, kb.IsGraphEnabled(), kb.ExtractConfig)
	}
	return associationHash(fields...)
}
func associationWriter(kb *types.KnowledgeBase) string {
	if kb.WikiConfig != nil && kb.WikiConfig.SynthesisModelID != "" {
		return kb.WikiConfig.SynthesisModelID
	}
	return kb.SummaryModelID
}
func (s *knowledgeBaseService) associationGraphAvailable(kb *types.KnowledgeBase) bool {
	return kb.IsGraphEnabled() && s.graphEngine != nil && strings.EqualFold(os.Getenv("NEO4J_ENABLE"), "true")
}
func associationDenied() error { return apperrors.NewForbiddenError("association access denied") }
func (s *knowledgeBaseService) startAssociation(ctx context.Context, id string, in types.AssociationRequest) (*types.AssociationRun, error) {
	if err := in.Normalize(); err != nil {
		return nil, apperrors.NewBadRequestError(err.Error())
	}
	r := types.AssociationRun{ID: uuid.NewString(), KB: id, Mode: in.Mode, Targets: strings.Join(in.Targets, ","), Creator: types.CallerFromContext(ctx).UserID, ParentID: in.ParentID, RequestKey: in.Key, RequestHash: associationHash(in.Mode, in.Targets, in.Documents, in.ParentID, in.Operation), State: "pending", Created: time.Now().UnixMilli()}
	if !access.AssociationAllowed(ctx, r, true) {
		return nil, associationDenied()
	}
	created := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Take the same lock as the change triggers before freezing the manifest.
		if err := tx.Exec("INSERT INTO association_states(kb,seeded) VALUES(?,true) ON CONFLICT(kb) DO UPDATE SET sequence_no=association_states.sequence_no", id).Error; err != nil {
			return err
		}
		var kb types.KnowledgeBase
		if err := tx.Where("id=?", id).Take(&kb).Error; err != nil {
			return apperrors.NewNotFoundError("knowledge base unavailable")
		}
		var blocked int64
		if err := tx.Table("association_legacy_ops").Where("kb=? AND disposition='blocked'", id).Count(&blocked).Error; err != nil {
			return err
		}
		if blocked > 0 {
			return apperrors.NewConflictError("Wiki migration needs review")
		}
		var prior []types.AssociationRun
		if err := tx.Where("kb=? AND creator=? AND request_key=?", id, r.Creator, r.RequestKey).Find(&prior).Error; err != nil {
			return err
		}
		if len(prior) > 0 {
			if prior[0].RequestHash != r.RequestHash {
				return apperrors.NewConflictError("idempotency key already used")
			}
			r = prior[0]
			return nil
		}
		if err := tx.Where("kb=? AND state IN ('pending','running','canceling')", id).Find(&prior).Error; err != nil {
			return err
		}
		if len(prior) > 0 {
			conflict := apperrors.NewConflictError("association build active")
			if access.AssociationAllowed(ctx, prior[0], false) {
				conflict.WithDetails(map[string]string{"run_id": prior[0].ID})
			}
			return conflict
		}
		if r.Has("graph") && !s.associationGraphAvailable(&kb) {
			return apperrors.NewBadRequestError("graph unavailable")
		}
		if r.Has("wiki") {
			if !kb.IsWikiEnabled() {
				return apperrors.NewBadRequestError("Wiki unavailable")
			}
			var modelID string
			var kind types.ModelType
			switch r.Mode {
			case "index":
				modelID, kind = kb.EmbeddingModelID, types.ModelTypeEmbedding
			case "full", "incremental":
				modelID, kind = associationWriter(&kb), types.ModelTypeKnowledgeQA
			}
			if kind != "" {
				var active int64
				if err := tx.Model(&types.Model{}).Where("id=? AND type=? AND status=? AND channel_id IN (?)", modelID, kind, types.ModelStatusActive, tx.Model(&types.ModelChannel{}).Select("id").Where("status='active'")).Count(&active).Error; err != nil {
					return err
				}
				if active != 1 {
					return apperrors.NewBadRequestError("required model unavailable")
				}
			}
		}
		if err := tx.Table("association_states").Where("kb=?", id).Pluck("sequence_no", &r.Snapshot).Error; err != nil {
			return err
		}
		r.Config = associationConfig(&kb, r)
		if len(in.Documents) > 0 {
			if in.Mode != "incremental" || r.Targets != "wiki" || len(in.Documents) > 100 {
				return apperrors.NewBadRequestError("invalid document selection")
			}
			if in.Operation == "retry_documents" {
				if err := validateWikiRetry(tx, id, in.Documents); err != nil {
					return err
				}
			}
		}
		if err := tx.Create(&r).Error; err != nil {
			return err
		}
		scope, payload := access.AssociationScope(r)
		if err := access.RecordTaskTx(ctx, tx, scope, payload); err != nil {
			return err
		}
		if err := freezeAssociations(tx, &kb, &r, in); err != nil {
			return err
		}
		if len(in.Documents) > 0 {
			marker := types.AssociationRunItem{ID: uuid.NewString(), RunID: r.ID, Kind: "selection", ObjectType: "scope", ObjectID: "documents", State: "snapshot"}
			if err := tx.Create(&marker).Error; err != nil {
				return err
			}
		}
		created = true
		return tx.Model(&r).Update("total", r.Total).Error
	})
	if err != nil {
		return nil, err
	}
	if created {
		s.DispatchAssociations(ctx)
	}
	return &r, nil
}

func validateWikiRetry(tx *gorm.DB, kb string, ids []string) error {
	var n int64
	err := tx.Raw(`SELECT count(*) FROM knowledges k WHERE k.knowledge_base_id=? AND k.id IN ? AND k.deleted_at IS NULL AND NOT k.version_stage AND k.enable_status='enabled' AND k.parse_status='completed' AND (
 SELECT i.state FROM association_run_items i JOIN association_runs r ON i.run_id=r.id WHERE r.kb=k.knowledge_base_id AND i.kind='wiki' AND i.object_id=k.id AND NOT EXISTS (SELECT 1 FROM association_changes c WHERE c.kb=r.kb AND c.kind='wiki' AND c.object_id=i.object_id AND c.seq>r.snapshot) ORDER BY r.created DESC,r.id DESC LIMIT 1
 ) IN ('failed','blocked','conflict')`, kb, ids).Scan(&n).Error
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		return apperrors.NewConflictError("Wiki documents unavailable for retry")
	}
	return nil
}

func associationPageRevision(p types.WikiPage) string {
	return associationHash(p.ID, p.Version, p.ContributionVersion, p.Status, p.LastEditSource, p.Title, p.Summary, p.Content, p.Slug, p.FolderID, p.ParentSlug, p.SourceRefs, p.ChunkRefs, p.Aliases)
}

// Snapshot all eligible contributors separately from the documents selected for work.
// A later file must never enter this run via a shared slug or a retry.
func freezeAssociations(tx *gorm.DB, kb *types.KnowledgeBase, r *types.AssociationRun, in types.AssociationRequest) error {
	add := func(items []types.AssociationRunItem) error {
		if len(items) == 0 {
			return nil
		}
		return tx.CreateInBatches(&items, 50).Error
	}
	var config []string
	if err := tx.Table("association_changes").Where("kb=? AND object_id=''", kb.ID).Pluck("kind", &config).Error; err != nil {
		return err
	}
	all := map[string]bool{}
	for _, k := range config {
		all[k] = true
	}
	if r.Mode == "full" {
		all["graph"] = true
		all["wiki"] = true
		all["vector"] = true
	}
	if r.Mode == "index" || strings.HasPrefix(r.Mode, "repair_") {
		all["vector"] = true
	}
	if r.Mode == "full" || r.Mode == "incremental" {
		for _, kind := range in.Targets {
			for after := ""; ; {
				// Include removals even when their original document has already gone away.
				var rows []struct {
					ID, FileHash, FilePath, ParseStatus, EnableStatus string
					Seq                                               int64
					Live                                              bool
				}
				sql := `SELECT d.id,coalesce(k.file_hash,'') AS file_hash,coalesce(k.file_path,'') AS file_path,coalesce(k.parse_status,'') AS parse_status,coalesce(k.enable_status,'') AS enable_status,coalesce(c.seq,0) AS seq,k.id IS NOT NULL AS live FROM (
    SELECT id FROM knowledges WHERE knowledge_base_id=? AND deleted_at IS NULL AND NOT version_stage
    UNION SELECT object_id FROM association_changes WHERE kb=? AND kind=? AND object_id<>''
   ) d LEFT JOIN knowledges k ON k.id=d.id AND k.knowledge_base_id=? AND k.deleted_at IS NULL AND NOT k.version_stage
   LEFT JOIN association_changes c ON c.kb=? AND c.kind=? AND c.object_id=d.id WHERE d.id>?`
				args := []any{kb.ID, kb.ID, kind, kb.ID, kb.ID, kind, after}
				if len(in.Documents) > 0 {
					sql += " AND d.id IN ?"
					args = append(args, in.Documents)
				} else if r.ParentID != "" {
					sql += " AND d.id IN (SELECT object_id FROM association_run_items WHERE run_id=? AND (kind=? OR (kind='match' AND ?='graph')) AND state IN ('failed','blocked','conflict','pending','mapped'))"
					args = append(args, r.ParentID, kind, kind)
				} else if !all[kind] {
					sql += " AND c.seq IS NOT NULL"
				}
				if err := tx.Raw(sql+" ORDER BY d.id LIMIT 100", args...).Scan(&rows).Error; err != nil {
					return err
				}
				if len(rows) == 0 {
					break
				}
				after = rows[len(rows)-1].ID
				var docs []wikiDocumentCandidate
				for _, v := range rows {
					if v.Live && v.EnableStatus == "enabled" {
						docs = append(docs, wikiDocumentCandidate{ID: v.ID, KnowledgeBaseID: kb.ID, FileHash: v.FileHash, FilePath: v.FilePath})
					}
				}
				revisions, err := (&DocumentProgressService{db: tx}).wikiDocumentRevisions(tx.Statement.Context, docs)
				if err != nil {
					return err
				}
				items := make([]types.AssociationRunItem, 0, len(rows))
				for _, v := range rows {
					item := types.AssociationRunItem{ID: uuid.NewString(), RunID: r.ID, Kind: kind, ObjectType: "document", ObjectID: v.ID, Revision: revisions[v.ID], Seq: v.Seq, State: "pending"}
					if item.Revision != "" {
						if v.ParseStatus != "completed" {
							item.Reason = "document_not_ready"
						} else if kind == "graph" {
							if item.Generation, err = graphBuild(tx, kb.ID, v.ID); err != nil {
								return err
							}
							if item.Generation == "" {
								item.Reason = "graph_not_ready"
							}
						}
					}
					items = append(items, item)
				}
				if err := add(items); err != nil {
					return err
				}
				r.Total += len(items)
			}
		}
	}
	if !r.Has("wiki") {
		return nil
	}
	if err := freezeSharedSources(tx, kb.ID, r); err != nil {
		return err
	}
	for after := ""; ; {
		var pages []types.WikiPage
		q := tx.Where("knowledge_base_id=? AND id>?", kb.ID, after)
		if r.Mode == "index" {
			q = q.Where("status='published'")
		}
		if err := q.Order("id").Limit(64).Find(&pages).Error; err != nil {
			return err
		}
		if len(pages) == 0 {
			break
		}
		after = pages[len(pages)-1].ID
		var items []types.AssociationRunItem
		ids := make([]string, 0, len(pages))
		for _, p := range pages {
			ids = append(ids, p.ID)
		}
		var changes []struct {
			ObjectID string
			Seq      int64
		}
		if err := tx.Table("association_changes").Select("object_id,seq").Where("kb=? AND kind='vector' AND object_id IN ?", kb.ID, ids).Scan(&changes).Error; err != nil {
			return err
		}
		sequences := map[string]int64{}
		for _, c := range changes {
			sequences[c.ObjectID] = c.Seq
		}
		for _, p := range pages {
			// The frozen baseline detects edits and new slugs during generation.
			revision := associationPageRevision(p)
			if r.Mode != "index" {
				items = append(items, types.AssociationRunItem{ID: uuid.NewString(), RunID: r.ID, Kind: "baseline", ObjectType: "page", ObjectID: p.ID, Revision: revision, Generation: p.Slug, State: "snapshot"})
			}
			if p.Status != "published" || len(in.Documents) > 0 || p.PageType == types.WikiPageTypeIndex {
				continue
			}
			seq := sequences[p.ID]
			kind := "vector"
			if strings.HasPrefix(r.Mode, "repair_") {
				kind = r.Mode
			}
			if r.ParentID != "" {
				var n int64
				if err := tx.Model(&types.AssociationRunItem{}).Where("run_id=? AND kind=? AND object_id=? AND state IN ('pending','failed','conflict','blocked')", r.ParentID, kind, p.ID).Count(&n).Error; err != nil {
					return err
				}
				if n == 0 {
					continue
				}
			} else if !all["vector"] && seq == 0 {
				continue
			}
			if kind == "vector" && kb.EmbeddingModelID == "" {
				continue
			}
			items = append(items, types.AssociationRunItem{ID: uuid.NewString(), RunID: r.ID, Kind: kind, ObjectType: "page", ObjectID: p.ID, Revision: revision, State: "pending", Seq: seq})
			r.Total++
		}
		if err := add(items); err != nil {
			return err
		}
	}
	return nil
}

func freezeSharedSources(tx *gorm.DB, kb string, r *types.AssociationRun) error {
	if r.Mode == "index" || strings.HasPrefix(r.Mode, "repair_") {
		return nil
	}
	// Expand the connected source set in SQL, with the item key as the visited set.
	for {
		var docs []wikiDocumentCandidate
		if err := tx.Raw(`SELECT DISTINCT k.id,k.knowledge_base_id,k.file_hash,k.file_path FROM association_run_items i
 JOIN association_dependencies a ON a.kb=? AND a.doc=i.object_id JOIN association_dependencies b ON b.kb=a.kb AND b.page_id=a.page_id
 JOIN knowledges k ON k.id=b.doc AND k.knowledge_base_id=b.kb AND k.deleted_at IS NULL AND NOT k.version_stage AND k.enable_status='enabled' AND k.parse_status='completed'
 WHERE i.run_id=? AND i.kind='wiki' AND NOT EXISTS(SELECT 1 FROM association_run_items x WHERE x.run_id=i.run_id AND x.kind='wiki' AND x.object_id=k.id) ORDER BY k.id LIMIT 100`, kb, r.ID).Scan(&docs).Error; err != nil {
			return err
		}
		if len(docs) == 0 {
			return nil
		}
		revisions, err := (&DocumentProgressService{db: tx}).wikiDocumentRevisions(tx.Statement.Context, docs)
		if err != nil {
			return err
		}
		var items []types.AssociationRunItem
		for _, d := range docs {
			items = append(items, types.AssociationRunItem{ID: uuid.NewString(), RunID: r.ID, Kind: "wiki", ObjectType: "document", ObjectID: d.ID, Revision: revisions[d.ID], State: "pending", Seq: 0})
		}
		if err := tx.CreateInBatches(&items, 50).Error; err != nil {
			return err
		}
		r.Total += len(items)
	}
}
