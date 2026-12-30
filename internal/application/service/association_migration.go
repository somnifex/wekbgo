package service

import (
	"encoding/json"
	"fmt"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MigrateAssociationQueue runs before lease recovery or reset. Rename queue rows
// in place so the plan, map checkpoints and page audit survive their cascading FKs.
// Archived results and dead letters are already durable and are never dispatched.
func MigrateAssociationQueue(db *gorm.DB) error {
	for {
		size := 0
		err := db.Transaction(func(tx *gorm.DB) error {
			var ops []struct {
				ID                                              int64
				Scope, ScopeID, Op, DedupKey, Payload, TaskType string
			}
			if err := tx.Table("task_pending_ops").Select("id,scope,scope_id,op,dedup_key,CAST(payload AS text) AS payload,task_type").Clauses(clause.Locking{Strength: "UPDATE"}).Where("task_type IN ?", []string{types.TypeWikiIngest, types.TypeWikiFinalize}).Order("id").Limit(100).Find(&ops).Error; err != nil {
				return err
			}
			size = len(ops)
			for _, row := range ops {
				kb, doc := row.ScopeID, row.DedupKey
				var op WikiPendingOp
				valid := json.Unmarshal([]byte(row.Payload), &op) == nil && op.KnowledgeID == doc && op.Op == WikiOpIngest && row.Scope == types.TaskScopeKnowledgeBase
				disposition := "archived"
				attempt := op.Attempt
				if row.TaskType == types.TypeWikiIngest && row.Op == WikiOpIngest {
					var plans []types.WikiIngestPlan
					if err := tx.Where("pending_op_id=?", row.ID).Find(&plans).Error; err != nil {
						return err
					}
					if len(plans) > 0 {
						p := plans[0]
						attempt = p.SourceAttempt
						valid = valid && p.KnowledgeID == doc && p.KnowledgeBaseID == kb
					}
					var owner struct {
						Pending, Latest int
						Status          string
					}
					if err := tx.Raw(`SELECT k.pending_subtasks_count AS pending,k.parse_status AS status,coalesce((SELECT max(attempt) FROM knowledge_processing_spans a WHERE a.knowledge_id=k.id),0) AS latest FROM knowledges k WHERE k.id=? AND k.knowledge_base_id=? AND k.deleted_at IS NULL`, doc, kb).Scan(&owner).Error; err != nil {
						return err
					}
					switch {
					case op.ManualRetry:
						disposition = "manual_retry"
					case owner.Status != "finalizing" || owner.Pending <= 0:
						disposition = "inactive"
					case !valid || attempt <= 0 || owner.Latest < attempt:
						disposition = "blocked"
					case owner.Latest > attempt:
						disposition = "superseded"
					default:
						var other, released int64
						if err := tx.Table("association_legacy_ops").Where("kb=? AND doc=? AND attempt=? AND disposition='released'", kb, doc, attempt).Count(&released).Error; err != nil {
							return err
						}
						if err := tx.Table("task_pending_ops").Where("scope=? AND scope_id=? AND dedup_key=? AND op IN ('ready','sent','running') AND task_type<>?", types.TaskScopeDocument, doc, fmt.Sprintf("%s/%d", kb, attempt), types.TypeKnowledgePostProcess).Count(&other).Error; err != nil {
							return err
						}
						if released > 0 {
							disposition = "duplicate"
						} else if int64(owner.Pending) != other+1 {
							disposition = "blocked"
						} else {
							if err := repository.ReleaseWikiSlot(tx, kb, doc, attempt); err != nil {
								return err
							}
							disposition = "released"
						}
					}
				}
				if err := tx.Exec("INSERT INTO association_legacy_ops(op_id,kb,doc,attempt,disposition,payload) VALUES(?,?,?,?,?,?)", row.ID, kb, doc, attempt, disposition, row.Payload).Error; err != nil {
					return err
				}
				if err := tx.Exec("UPDATE task_pending_ops SET task_type=?,claim_epoch=claim_epoch+1,claimed_at=NULL WHERE id=?", "archived:"+row.TaskType, row.ID).Error; err != nil {
					return err
				}
				if row.TaskType == types.TypeWikiIngest && doc != "" {
					if err := tx.Exec("UPDATE association_states SET sequence_no=sequence_no+1 WHERE kb=?", kb).Error; err != nil {
						return err
					}
					if err := tx.Exec(`INSERT INTO association_changes(kb,kind,object_id,seq,reason) SELECT kb,'wiki',?,sequence_no,'migration' FROM association_states WHERE kb=? ON CONFLICT(kb,kind,object_id) DO UPDATE SET seq=excluded.seq,reason=excluded.reason`, doc, kb).Error; err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if size < 100 {
			return nil
		}
	}
}
