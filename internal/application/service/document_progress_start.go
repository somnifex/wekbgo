package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/types"
)

// DocumentWikiStartRequest bounds one operator request, not the automatic worker pool.
type DocumentWikiStartRequest struct {
	KnowledgeID     string `json:"knowledge_id,omitempty"`
	KnowledgeBaseID string `json:"knowledge_base_id,omitempty"`
	Search          string `json:"search,omitempty"`
	Count           int    `json:"count"`
}

// Valid rejects unbounded requests and ambiguous single-document batches.
func (r DocumentWikiStartRequest) Valid() bool {
	return r.Count >= 1 && r.Count <= 100 && validWikiStartKnowledgeID(r.KnowledgeID) &&
		validWikiStartKnowledgeID(r.KnowledgeBaseID) &&
		utf8.RuneCountInString(r.Search) <= 200 && (r.KnowledgeID == "" || r.Count == 1)
}

// DocumentWikiStartResult reports queue acceptance, never completed Wiki generation.
type DocumentWikiStartResult struct {
	RunIDs        []string `json:"run_ids"`
	Requested     int      `json:"requested"`
	Started       int      `json:"started"`
	AlreadyQueued int      `json:"already_queued"`
}

// StartWiki groups the selected pending changes into one manual build per knowledge base.
func (s *DocumentProgressService) StartWiki(
	ctx context.Context, request DocumentWikiStartRequest,
) (*DocumentWikiStartResult, error) {
	if !request.Valid() {
		return nil, errors.New("invalid Wiki start request")
	}
	result := &DocumentWikiStartResult{Requested: request.Count}
	store := access.PermissionStore{DB: s.db}
	_, rebuild, err := store.DocumentTaskScope(ctx, request.KnowledgeBaseID)
	if err != nil {
		return nil, err
	}
	if len(rebuild) == 0 {
		return result, nil
	}
	if s.builds == nil {
		return nil, errors.New("association service unavailable")
	}
	query := s.query(ctx, DocumentProgressFilter{KnowledgeBaseID: request.KnowledgeBaseID, Search: request.Search, Status: "all"}).
		Where("k.knowledge_base_id IN ? AND NOT k.version_stage AND k.parse_status='completed' AND k.enable_status='enabled'", rebuild).
		Where(s.wikiEnabledSQL()).Joins("JOIN association_changes c ON c.kb=k.knowledge_base_id AND c.kind='wiki' AND c.object_id=k.id")
	if request.KnowledgeID != "" {
		query = query.Where("k.id=?", request.KnowledgeID)
	}
	var docs []struct {
		ID, KnowledgeBaseID string
		Active              bool
	}
	if err := query.Select("k.id,k.knowledge_base_id,EXISTS(SELECT 1 FROM association_runs r WHERE r.kb=k.knowledge_base_id AND r.state IN ('pending','running','canceling')) AS active").Order("c.seq,k.id").Limit(request.Count).Scan(&docs).Error; err != nil {
		return nil, err
	}
	groups := map[string][]string{}
	for _, d := range docs {
		if d.Active {
			result.AlreadyQueued++
			continue
		}
		groups[d.KnowledgeBaseID] = append(groups[d.KnowledgeBaseID], d.ID)
	}
	for kb, ids := range groups {
		run, err := s.builds.Association(ctx, kb, "create", "", types.AssociationRequest{Mode: "incremental", Targets: []string{"wiki"}, Key: uuid.NewString(), Documents: ids})
		if err != nil {
			return result, err
		}
		result.RunIDs = append(result.RunIDs, run.(*types.AssociationRun).ID)
		result.Started += len(ids)
	}
	return result, nil
}

func validWikiStartKnowledgeID(id string) bool {
	return len(id) <= 64 && strings.TrimSpace(id) == id
}
