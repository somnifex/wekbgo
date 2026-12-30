package service

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/somnifex/wekbgo/internal/types"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

type associationGraphReader interface {
	ListAssociationEntities(context.Context, string, string, string, int) ([]string, error)
	AssociationEvidence(context.Context, string, string, []string, string) ([]types.GraphStep, string, error)
}
type associationEntity struct{ KB, Doc, Name, Normalized, EntityType, Revision, Generation, Evidence string }
type associationProof struct {
	Document   string   `json:"document"`
	Title      string   `json:"title"`
	Name       string   `json:"name"`
	EntityType string   `json:"entity_type"`
	Aliases    []string `json:"aliases,omitempty"`
	Chunk      string   `json:"chunk"`
	Snippet    string   `json:"snippet"`
	Revision   string   `json:"revision"`
	Generation string   `json:"generation"`
}
type entityCandidate struct{ ID, KB, LeftDoc, LeftName, RightDoc, RightName, Fingerprint, State, Evidence, RunID, Reviewer string }

func (entityCandidate) TableName() string { return "graph_entity_candidates" }
func entityKey(s string) string {
	return cases.Fold().String(norm.NFC.String(strings.Join(strings.Fields(s), " ")))
}
func (s *knowledgeBaseService) entityEvidence(ctx context.Context, kb, doc, revision, generation string, names []string) (map[string]associationProof, error) {
	graph, ok := s.graphEngine.(associationGraphReader)
	if !ok || generation == "" {
		return nil, errors.New("graph unavailable")
	}
	scope := retrievalScope{kb: &types.KnowledgeBase{ID: kb}, documents: []string{doc}}
	out := map[string]associationProof{}
	for after := ""; ; {
		steps, next, err := graph.AssociationEvidence(ctx, kb, doc, names, after)
		if err != nil {
			return nil, err
		}
		for _, step := range steps {
			if _, ok := out[step.From.Name]; ok || step.From.KnowledgeID != doc || len(step.From.Chunks) > 512 || len(step.To.Chunks) > 512 || len(step.Chunks) > 512 || len(step.Proofs) > 512 {
				continue
			}
			step.Proofs = buildProofs(step.Proofs, generation)
			ids := append(append([]string{}, step.From.Chunks...), step.To.Chunks...)
			ids = append(ids, step.Chunks...)
			chunks, err := scope.chunks(s.db.WithContext(ctx), ids)
			if err != nil {
				return nil, err
			}
			if !verifiedStep(step, chunks) {
				continue
			}
			h := chunks[step.Chunks[0]]
			text := []rune(h.Content)
			out[step.From.Name] = associationProof{Document: doc, Title: h.Title, Name: step.From.Name, EntityType: step.From.EntityType, Aliases: step.From.Aliases, Chunk: h.ID, Snippet: string(text[:min(len(text), 300)]), Revision: revision, Generation: generation}
		}
		if next == "" || len(out) == len(names) {
			return out, nil
		}
		if next <= after {
			return nil, errors.New("invalid graph cursor")
		}
		after = next
	}
}
func (w *associationWorker) checkDocument(tx *gorm.DB, item types.AssociationRunItem) error {
	var current []wikiDocumentCandidate
	if err := tx.Model(&types.Knowledge{}).Select("id,knowledge_base_id,file_hash,file_path").Where("knowledge_base_id=? AND id=? AND NOT version_stage AND enable_status='enabled' AND parse_status='completed'", w.kb.ID, item.ObjectID).Find(&current).Error; err != nil {
		return err
	}
	revs, err := (&DocumentProgressService{db: tx}).wikiDocumentRevisions(tx.Statement.Context, current)
	if err != nil {
		return err
	}
	if revs[item.ObjectID] != item.Revision {
		return errAssociationConflict
	}
	var changed int64
	if err := tx.Table("association_changes").Where("kb=? AND kind=? AND object_id=? AND seq>?", w.kb.ID, item.Kind, item.ObjectID, w.run.Snapshot).Count(&changed).Error; err != nil {
		return err
	}
	if changed > 0 {
		return errAssociationConflict
	}
	if item.Kind == "graph" && item.Revision != "" {
		generation, err := graphBuild(tx, w.kb.ID, item.ObjectID)
		if err != nil {
			return err
		}
		if generation == "" || generation != item.Generation {
			return errAssociationConflict
		}
	}
	return nil
}
func (w *associationWorker) buildGraph(item types.AssociationRunItem) error {
	graph, ok := w.service.graphEngine.(associationGraphReader)
	if !ok {
		return w.failItem(item, "blocked", "graph_unavailable")
	}
	if item.Kind == "match" {
		return w.matchEntities(item)
	}
	kb, doc := w.kb.ID, item.ObjectID
	for {
		ctx, err := w.authorize()
		if err != nil {
			return err
		}
		var names []string
		var entities []associationEntity
		if item.Revision != "" {
			names, err = graph.ListAssociationEntities(ctx, kb, doc, item.CursorValue, 100)
			if err != nil {
				return w.failItem(item, "failed", "graph_read_failed")
			}
			if len(names) > 0 {
				proofs, err := w.service.entityEvidence(ctx, kb, doc, item.Revision, item.Generation, names)
				if err != nil {
					return w.failItem(item, "failed", "graph_read_failed")
				}
				for _, proof := range proofs {
					data, _ := json.Marshal(proof)
					seen := map[string]bool{}
					for _, name := range append([]string{proof.Name}, proof.Aliases...) {
						key := entityKey(name)
						if key == "" || seen[key] || len(key) > 512 || len(proof.Name) > 512 {
							continue
						}
						seen[key] = true
						entities = append(entities, associationEntity{KB: kb, Doc: doc, Name: proof.Name, Normalized: key, EntityType: proof.EntityType, Generation: item.Generation, Revision: item.Revision, Evidence: string(data)})
					}
				}
			}
		}
		err = w.commit(func(tx *gorm.DB) error {
			if err := w.checkDocument(tx, item); err != nil {
				return err
			}
			if item.CursorValue == "" {
				if err := tx.Exec("DELETE FROM association_entities WHERE kb=? AND doc=?", kb, doc).Error; err != nil {
					return err
				}
			}
			if len(entities) > 0 {
				if err := tx.Table("association_entities").Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&entities, 60).Error; err != nil {
					return err
				}
			}
			if len(names) == 100 {
				return tx.Model(&item).Update("cursor_value", names[len(names)-1]).Error
			}
			if item.Revision == "" {
				return w.finishItem(tx, item, "succeeded", "")
			}
			var n int64
			if err := tx.Table("association_entities").Where("kb=? AND doc=?", kb, doc).Count(&n).Error; err != nil {
				return err
			}
			if n == 0 {
				return w.finishItem(tx, item, "blocked", "graph_not_ready")
			}
			// Matching starts only after the directory phase for the entire run.
			return tx.Model(&item).Updates(map[string]any{"kind": "match", "cursor_value": ""}).Error
		})
		if err != nil || len(names) < 100 {
			return err
		}
		item.CursorValue = names[len(names)-1]
	}
}
func (w *associationWorker) matchEntities(item types.AssociationRunItem) error {
	db := w.service.db.WithContext(w.ctx)
	kb := w.kb.ID
	for {
		var names []string
		if err := db.Table("association_entities").Distinct("name").Where("kb=? AND doc=? AND name>?", kb, item.ObjectID, item.CursorValue).Order("name").Limit(100).Pluck("name", &names).Error; err != nil {
			return err
		}
		done := len(names) < 100
		truncated := false
		err := w.commit(func(tx *gorm.DB) error {
			original := item
			original.Kind = "graph"
			if err := w.checkDocument(tx, original); err != nil {
				return err
			}
			var count int
			if err := tx.Raw("SELECT candidates FROM association_runs WHERE id=?", w.run.ID).Scan(&count).Error; err != nil {
				return err
			}
			for _, name := range names {
				var pairs []struct{ FirstProof, SecondProof string }
				if err := tx.Raw(`SELECT DISTINCT a.evidence AS first_proof,b.evidence AS second_proof FROM association_entities a JOIN association_entities b ON a.kb=b.kb AND a.normalized=b.normalized AND a.doc<>b.doc
     WHERE a.kb=? AND a.doc=? AND a.name=? AND (a.entity_type='' OR b.entity_type='' OR lower(a.entity_type)=lower(b.entity_type)) ORDER BY first_proof,second_proof LIMIT 21`, kb, item.ObjectID, name).Scan(&pairs).Error; err != nil {
					return err
				}
				if len(pairs) > 20 {
					truncated = true
					pairs = pairs[:20]
				}
				for _, p := range pairs {
					if count >= 100000 {
						truncated = true
						break
					}
					var a, b associationProof
					if json.Unmarshal([]byte(p.FirstProof), &a) != nil || json.Unmarshal([]byte(p.SecondProof), &b) != nil {
						return errors.New("invalid association evidence")
					}
					if a.Document > b.Document {
						a, b = b, a
					}
					var active int64
					if err := tx.Model(&types.EntityMapping{}).Where("kb=? AND left_doc=? AND left_name=? AND right_doc=? AND right_name=? AND left_revision=? AND right_revision=? AND left_generation=? AND right_generation=?", kb, a.Document, a.Name, b.Document, b.Name, a.Revision, b.Revision, a.Generation, b.Generation).Count(&active).Error; err != nil {
						return err
					}
					if active > 0 {
						continue
					}
					data, _ := json.Marshal([]associationProof{a, b})
					fingerprint := associationHash(a.Document, a.Name, a.Revision, a.Generation, b.Document, b.Name, b.Revision, b.Generation)
					res := tx.Exec(`INSERT INTO graph_entity_candidates(id,kb,left_doc,left_name,right_doc,right_name,fingerprint,state,evidence,run_id) VALUES(?,?,?,?,?,?,?,'pending',?,?)
       ON CONFLICT(kb,left_doc,left_name,right_doc,right_name) DO UPDATE SET id=excluded.id,fingerprint=excluded.fingerprint,state='pending',evidence=excluded.evidence,run_id=excluded.run_id,reviewer=''
       WHERE graph_entity_candidates.fingerprint<>excluded.fingerprint OR graph_entity_candidates.state='stale'`, uuid.NewString(), kb, a.Document, a.Name, b.Document, b.Name, fingerprint, string(data), w.run.ID)
					if res.Error != nil {
						return res.Error
					}
					count += int(res.RowsAffected)
				}
			}
			if err := w.owned(tx).Update("candidates", count).Error; err != nil {
				return err
			}
			if truncated {
				return w.finishItem(tx, item, "failed", "candidate_limit")
			}
			if !done {
				return tx.Model(&item).Update("cursor_value", names[len(names)-1]).Error
			}
			item.Kind = "graph"
			return w.finishItem(tx, item, "succeeded", "")
		})
		if err != nil || done || truncated {
			return err
		}
		item.CursorValue = names[len(names)-1]
	}
}
