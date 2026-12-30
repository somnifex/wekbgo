package service

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
)

func (s *knowledgeBaseService) associationCandidates(ctx context.Context, kb, op, id, cursor string) (any, error) {
	db := s.db.WithContext(ctx)
	invalid := apperrors.NewNotFoundError("candidate unavailable")
	if op == "candidates" {
		var rows []entityCandidate
		if err := db.Where("kb=? AND state='pending' AND id>?", kb, cursor).Order("id").Limit(51).Find(&rows).Error; err != nil {
			return nil, err
		}
		next := ""
		if len(rows) > 50 {
			rows = rows[:50]
			next = rows[49].ID
		}
		items := []map[string]any{}
		for _, v := range rows {
			var pair []associationProof
			if json.Unmarshal([]byte(v.Evidence), &pair) != nil || len(pair) != 2 {
				continue
			}
			items = append(items, map[string]any{"id": v.ID, "left": pair[0], "right": pair[1]})
		}
		return map[string]any{"items": items, "next": next}, nil
	}
	var row entityCandidate
	if err := db.Where("kb=? AND id=? AND state IN ('pending','confirmed')", kb, id).Take(&row).Error; err != nil {
		return nil, invalid
	}
	if op == "reject" {
		res := db.Model(&row).Where("state='pending' AND fingerprint=?", row.Fingerprint).Updates(map[string]any{"state": "rejected", "reviewer": types.CallerFromContext(ctx).UserID})
		if res.RowsAffected != 1 {
			return nil, invalid
		}
		return map[string]string{"id": row.ID, "state": "rejected"}, nil
	}
	return s.confirmAssociation(ctx, kb, types.EntityMapping{LeftDoc: row.LeftDoc, LeftName: row.LeftName, RightDoc: row.RightDoc, RightName: row.RightName}, &row)
}
func (s *knowledgeBaseService) confirmAssociation(ctx context.Context, kb string, m types.EntityMapping, candidate *entityCandidate) ([]types.EntityMapping, error) {
	invalid := apperrors.NewConflictError("entity evidence changed")
	rev, err := s.liveRevisions(ctx, kb, []string{m.LeftDoc, m.RightDoc})
	if err != nil || len(rev) != 2 {
		return nil, invalid
	}
	db := s.db.WithContext(ctx)
	m.ID = uuid.NewString()
	m.KB = kb
	m.LeftRevision = rev[m.LeftDoc]
	m.RightRevision = rev[m.RightDoc]
	m.Basis = "manual"
	for _, side := range []struct {
		doc, name  string
		generation *string
	}{{m.LeftDoc, m.LeftName, &m.LeftGeneration}, {m.RightDoc, m.RightName, &m.RightGeneration}} {
		gen, err := graphBuild(db, kb, side.doc)
		if err != nil || gen == "" {
			return nil, invalid
		}
		*side.generation = gen
		evidence, err := s.entityEvidence(ctx, kb, side.doc, rev[side.doc], gen, []string{side.name})
		if err != nil || evidence[side.name].Chunk == "" {
			return nil, invalid
		}
	}
	fingerprint := associationHash(m.LeftDoc, m.LeftName, m.LeftRevision, m.LeftGeneration, m.RightDoc, m.RightName, m.RightRevision, m.RightGeneration)
	if candidate != nil {
		if candidate.Fingerprint != fingerprint {
			return nil, invalid
		}
		m.Basis = candidate.ID
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("UPDATE association_states SET sequence_no=sequence_no WHERE kb=?", kb).Error; err != nil {
			return err
		}
		scoped := knowledgeBaseService{db: tx}
		latest, err := scoped.liveRevisions(ctx, kb, []string{m.LeftDoc, m.RightDoc})
		if err != nil || latest[m.LeftDoc] != m.LeftRevision || latest[m.RightDoc] != m.RightRevision {
			return invalid
		}
		if !mappingGenerationsValid(tx, m) {
			return invalid
		}
		review := tx.Model(&entityCandidate{})
		if candidate != nil {
			review = review.Where("id=?", candidate.ID)
		}
		result := review.Where("kb=? AND left_doc=? AND left_name=? AND right_doc=? AND right_name=? AND fingerprint=? AND state IN ('pending','confirmed')", kb, m.LeftDoc, m.LeftName, m.RightDoc, m.RightName, fingerprint).Updates(map[string]any{"state": "confirmed", "reviewer": types.CallerFromContext(ctx).UserID})
		if result.Error != nil {
			return result.Error
		}
		if candidate != nil && result.RowsAffected != 1 {
			return invalid
		}
		if err := tx.Exec(`INSERT INTO graph_entity_mappings(id,kb,left_doc,left_name,left_revision,right_doc,right_name,right_revision,left_generation,right_generation,basis) VALUES(?,?,?,?,?,?,?,?,?,?,?)
    ON CONFLICT(kb,left_doc,left_name,right_doc,right_name) DO UPDATE SET left_revision=excluded.left_revision,right_revision=excluded.right_revision,left_generation=excluded.left_generation,right_generation=excluded.right_generation,basis=excluded.basis
    WHERE graph_entity_mappings.left_revision<>excluded.left_revision OR graph_entity_mappings.right_revision<>excluded.right_revision OR graph_entity_mappings.left_generation<>excluded.left_generation OR graph_entity_mappings.right_generation<>excluded.right_generation`, m.ID, kb, m.LeftDoc, m.LeftName, m.LeftRevision, m.RightDoc, m.RightName, m.RightRevision, m.LeftGeneration, m.RightGeneration, m.Basis).Error; err != nil {
			return err
		}
		var saved types.EntityMapping
		if err := tx.Where("kb=? AND left_doc=? AND left_name=? AND right_doc=? AND right_name=?", kb, m.LeftDoc, m.LeftName, m.RightDoc, m.RightName).Take(&saved).Error; err != nil {
			return err
		}
		m = saved
		return nil
	})
	if err != nil {
		return nil, err
	}
	return []types.EntityMapping{m}, nil
}
func mappingGenerationsValid(db *gorm.DB, m types.EntityMapping) bool {
	if m.LeftGeneration == "" || m.RightGeneration == "" {
		return false
	}
	a, err := graphBuild(db, m.KB, m.LeftDoc)
	if err != nil || a != m.LeftGeneration {
		return false
	}
	b, err := graphBuild(db, m.KB, m.RightDoc)
	return err == nil && b == m.RightGeneration
}
