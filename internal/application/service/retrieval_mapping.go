package service

import (
	"context"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"slices"
	"strings"
)

func (s *knowledgeBaseService) liveRevisions(ctx context.Context, kb string, docs []string) (map[string]string, error) {
	var candidates []wikiDocumentCandidate
	err := s.db.WithContext(ctx).Model(&types.Knowledge{}).Select("id,knowledge_base_id,file_hash,file_path").Where("knowledge_base_id=? AND id IN ? AND NOT version_stage AND enable_status='enabled' AND parse_status='completed' AND pending_subtasks_count=0", kb, docs).Find(&candidates).Error
	if err != nil {
		return nil, err
	}
	return (&DocumentProgressService{db: s.db}).wikiDocumentRevisions(ctx, candidates)
}
func (s *knowledgeBaseService) EntityMappings(ctx context.Context, kb, op string, m types.EntityMapping) ([]types.EntityMapping, error) {
	for _, a := range []policy.Action{policy.GraphEntityManage, policy.SearchExecute} {
		if ok, e := access.CheckPolicy(ctx, kb, a); e != nil || !ok {
			return nil, apperrors.NewForbiddenError("entity management denied")
		}
	}
	db := s.db.WithContext(ctx)
	invalid := apperrors.NewBadRequestError("select two current entities in different documents")
	switch op {
	case "confirm":
		if m.LeftDoc == m.RightDoc || strings.TrimSpace(m.LeftName) == "" || strings.TrimSpace(m.RightName) == "" || len(m.LeftName) > 512 || len(m.RightName) > 512 {
			return nil, invalid
		}
		if m.LeftDoc > m.RightDoc {
			m.LeftDoc, m.RightDoc = m.RightDoc, m.LeftDoc
			m.LeftName, m.RightName = m.RightName, m.LeftName
		}
		return s.confirmAssociation(ctx, kb, m, nil)
	case "split":
		if m.ID == "" {
			return nil, invalid
		}
		if err := db.Transaction(func(tx *gorm.DB) error {
			var row types.EntityMapping
			if err := tx.Where("kb=? AND id=?", kb, m.ID).Take(&row).Error; err != nil {
				return invalid
			}
			if err := tx.Model(&entityCandidate{}).Where("kb=? AND left_doc=? AND left_name=? AND right_doc=? AND right_name=?", kb, row.LeftDoc, row.LeftName, row.RightDoc, row.RightName).Updates(map[string]any{"state": "rejected", "reviewer": types.CallerFromContext(ctx).UserID}).Error; err != nil {
				return err
			}
			return tx.Delete(&row).Error
		}); err != nil {
			return nil, err
		}
		return []types.EntityMapping{}, nil
	case "mappings":
		rows := []types.EntityMapping{}
		if err := db.Where("kb=? AND left_generation<>'' AND right_generation<>''", kb).Order("id").Limit(500).Find(&rows).Error; err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			return rows, nil
		}
		docs := make([]string, 0, 2*len(rows))
		for _, row := range rows {
			docs = append(docs, row.LeftDoc, row.RightDoc)
		}
		slices.Sort(docs)
		rev, err := s.liveRevisions(ctx, kb, slices.Compact(docs))
		if err != nil {
			return nil, err
		}
		return slices.DeleteFunc(rows, func(row types.EntityMapping) bool {
			return rev[row.LeftDoc] == "" || rev[row.RightDoc] == "" || rev[row.LeftDoc] != row.LeftRevision || rev[row.RightDoc] != row.RightRevision || !mappingGenerationsValid(db, row)
		}), nil
	}
	return nil, invalid
}

type mappedEntity struct{ Name, Document string }

func (s *knowledgeBaseService) linkedEntities(ctx context.Context, r retrievalScope, node *types.GraphNode, limit int) ([]mappedEntity, error) {
	var links []types.EntityMapping
	db := s.db.WithContext(ctx).Where("kb=? AND ((left_doc=? AND left_name=?) OR (right_doc=? AND right_name=?))", r.kb.ID, node.KnowledgeID, node.Name, node.KnowledgeID, node.Name)
	if len(r.documents) > 0 {
		db = db.Where("left_doc IN ? AND right_doc IN ?", r.documents, r.documents)
	}
	if e := db.Order("id").Limit(limit).Find(&links).Error; e != nil || len(links) == 0 {
		return nil, e
	}
	docs := []string{}
	for _, l := range links {
		for _, d := range []string{l.LeftDoc, l.RightDoc} {
			if !slices.Contains(docs, d) {
				docs = append(docs, d)
			}
		}
	}
	rev, e := s.liveRevisions(ctx, r.kb.ID, docs)
	if e != nil {
		return nil, e
	}
	var out []mappedEntity
	for _, l := range links {
		if !mappingGenerationsValid(s.db.WithContext(ctx), l) || rev[l.LeftDoc] == "" || rev[l.RightDoc] == "" || rev[l.LeftDoc] != l.LeftRevision || rev[l.RightDoc] != l.RightRevision {
			continue
		}
		if l.LeftDoc == node.KnowledgeID {
			out = append(out, mappedEntity{l.RightName, l.RightDoc})
		} else {
			out = append(out, mappedEntity{l.LeftName, l.LeftDoc})
		}
	}
	return out, nil
}
