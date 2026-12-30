package service

import (
	"context"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"time"
)

func (s *knowledgeBaseService) RetrievalIndex(ctx context.Context, kb, op, after string) (any, error) {
	ctx, scopes, err := s.retrievalScopes(ctx, types.UnifiedQuery{KBs: []string{kb}})
	if err != nil {
		return nil, err
	}
	scope := scopes[0]
	if op == "capabilities" {
		return scope.kb.Capabilities(), nil
	}
	for _, a := range []policy.Action{policy.SearchDiagnostics, policy.IndexRebuild} {
		if a == policy.IndexRebuild && op != "rebuild" {
			continue
		}
		if ok, e := access.CheckPolicy(ctx, kb, a); e != nil || !ok {
			return nil, apperrors.NewForbiddenError("index access denied")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	db := s.db.WithContext(ctx)
	info := struct {
		Pages    int `json:"pages"`
		Cached   int `json:"cached"`
		Expected int `json:"expected"`
		Finished int `json:"finished"`
	}{}
	if op == "rebuild" {
		return nil, apperrors.NewBadRequestError("use association index build")
	}
	err = db.Raw(`SELECT (SELECT count(*) FROM wiki_pages WHERE knowledge_base_id=? AND deleted_at IS NULL AND status='published') AS pages,
 (SELECT count(DISTINCT v.page_id) FROM wiki_retrieval_vectors v JOIN wiki_pages p ON p.id=v.page_id WHERE v.kb=? AND p.deleted_at IS NULL AND p.status='published') AS cached,
 count(*) AS expected,count(CASE WHEN b.done THEN 1 END) AS finished FROM graph_build_chunks b JOIN knowledges k ON k.id=b.doc WHERE b.kb=? AND k.deleted_at IS NULL AND NOT k.version_stage`, kb, kb, kb).Scan(&info).Error

	return info, err
}
