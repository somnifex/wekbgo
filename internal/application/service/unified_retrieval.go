package service

import (
	"context"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/searchutil"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"slices"
	"sort"
	"strings"
	"time"
)

type retrievalScope struct {
	kb        *types.KnowledgeBase
	documents []string
}

func (s *knowledgeBaseService) retrievalScopes(ctx context.Context, q types.UnifiedQuery) (context.Context, []retrievalScope, error) {
	denied := apperrors.NewForbiddenError("retrieval scope denied")
	if scope, ok := types.APIKeyScopeFromContext(ctx); ok && !scope.HasCapability(types.APIKeyCapabilityRetrieve) {
		return ctx, nil, denied
	}
	ctx = access.WithPolicyAction(ctx, policy.SearchExecute)
	scopes := []retrievalScope{}
	matched := 0
	for _, id := range q.KBs {
		kb, err := s.repo.GetKnowledgeBaseByID(ctx, id)
		if err != nil || kb == nil {
			return ctx, nil, denied
		}
		grant, err := access.ResolveKB(ctx, kb, types.KBRead)
		if err != nil {
			return ctx, nil, denied
		}
		if q.Diagnostics {
			if ok, err := access.CheckPolicy(ctx, id, policy.SearchDiagnostics); err != nil || !ok {
				return ctx, nil, denied
			}
		}
		ctx = grant.WithGrant(ctx)
		kb.EnsureDefaults()
		scope := retrievalScope{kb: kb}
		if len(q.Documents) > 0 {
			err = s.db.WithContext(ctx).Model(&types.Knowledge{}).Where("knowledge_base_id=? AND id IN ? AND NOT version_stage AND enable_status='enabled' AND parse_status NOT IN ('deleting','cancelled')", id, q.Documents).Pluck("id", &scope.documents).Error
			if err != nil {
				return ctx, nil, err
			}
			matched += len(scope.documents)
			if len(scope.documents) == 0 {
				continue
			}
		}
		scopes = append(scopes, scope)
	}
	if matched != len(q.Documents) {
		return ctx, nil, denied
	}
	return ctx, scopes, nil
}
func (r retrievalScope) current(db *gorm.DB) *gorm.DB {
	db = db.Table(searchutil.CurrentChunkTables).Where(searchutil.CurrentChunk).Where("c.knowledge_base_id=? AND c.index_status IN ('ready','')", r.kb.ID)
	if len(r.documents) > 0 {
		db = db.Where("c.knowledge_id IN ?", r.documents)
	}
	return db
}
func (r retrievalScope) chunks(db *gorm.DB, ids []string) (map[string]types.UnifiedHit, error) {
	out := map[string]types.UnifiedHit{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID, KnowledgeID, Title, Content string
		ContentRevision                 int
	}
	err := r.current(db).Select("c.id,c.knowledge_id,k.title,c.content,c.content_revision").Where("c.id IN ?", ids).Scan(&rows).Error
	for _, row := range rows {
		out[row.ID] = types.UnifiedHit{ID: row.ID, KB: r.kb.ID, Doc: row.KnowledgeID, Title: row.Title, Content: row.Content, Revision: row.ContentRevision}
	}
	return out, err
}
func chooseSources(kb *types.KnowledgeBase, q types.UnifiedQuery) []string {
	if q.Mode == "combined" && len(q.Sources) > 0 {
		return q.Sources
	}
	if q.Mode != "combined" && q.Mode != "auto" {
		return []string{q.Mode}
	}
	caps := kb.Capabilities()
	list := []string{}
	if caps.Vector || caps.Keyword || caps.FAQ {
		list = append(list, "hybrid")
	}
	graph := len(q.Graph.Starts) > 0
	for _, word := range []string{"依赖", "关系", "负责", "归属", "上游", "下游", "维护", "关联", "depend", "relat", "owner"} {
		graph = graph || strings.Contains(strings.ToLower(q.Query), word)
	}
	if caps.Wiki && (q.Mode == "combined" || !graph || len(list) == 0) {
		list = append(list, "wiki")
	}
	if caps.Graph && (q.Mode == "combined" || graph || len(list) == 0) {
		list = append(list, "graph")
	}
	return list
}

// Ranking is per source within a KB. Duplicate references never cast a second vote.
func fuseEvidence(hits []types.UnifiedHit, source string, rows []types.UnifiedHit) []types.UnifiedHit {
	index := map[string]int{}
	for i, h := range hits {
		index[h.ID] = i
	}
	for i, row := range rows {
		pos, ok := index[row.ID]
		if !ok {
			pos = len(hits)
			index[row.ID] = pos
			row.Ranks = map[string]int{}
			hits = append(hits, row)
		}
		h := &hits[pos]
		if h.Ranks[source] > 0 {
			continue
		}
		h.Ranks[source] = i + 1
		h.Sources = append(h.Sources, source)
		h.Score += 1 / float64(61+i)
	}
	return hits
}
func (s *knowledgeBaseService) UnifiedSearch(ctx context.Context, q types.UnifiedQuery) (*types.UnifiedResult, error) {
	if err := q.Normalize(); err != nil {
		return nil, apperrors.NewBadRequestError(err.Error())
	}
	ctx, scopes, err := s.retrievalScopes(ctx, q)
	if err != nil {
		return nil, err
	}
	out := &types.UnifiedResult{Results: []types.UnifiedHit{}, Pages: []types.WikiHit{}, Paths: []types.EvidencePath{}, Status: map[string]string{}}
	successful := 0
	for _, scope := range scopes {
		id := scope.kb.ID
		for _, src := range chooseSources(scope.kb, q) {
			key := id + ":" + src
			rows := []types.UnifiedHit{}
			status := "ok"
			var failure error
			leg, cancel := context.WithTimeout(ctx, 15*time.Second)
			switch src {
			case "hybrid":
				leg, report := types.NewRetrievalReport(leg)
				count := q.TopK
				if q.Rerank.IsEnabled() {
					count = max(count, types.DefaultRetrievalTopK)
				}
				hits, e := s.HybridSearch(leg, id, types.SearchParams{QueryText: q.Query, MatchCount: count, KnowledgeIDs: scope.documents, SkipContextEnrichment: true})
				failure = e
				var meta types.RetrievalMeta
				report.Apply(&meta)
				if meta.Partial {
					status = "partial"
				}
				for _, h := range hits {
					if h == nil || len(scope.documents) > 0 && !slices.Contains(scope.documents, h.KnowledgeID) {
						continue
					}
					rows = append(rows, types.UnifiedHit{ID: h.ID, KB: id, Doc: h.KnowledgeID, Title: h.KnowledgeTitle, Content: h.Content, Revision: h.ContentRevision})
				}
			case "wiki":
				rows, status, failure = s.wikiRecall(leg, scope, q, out)
			case "graph":
				rows, status, failure = s.pathRecall(leg, scope, q, out)
			}
			cancel()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if failure != nil {
				out.Status[key] = "failed"
				out.Partial = true
				continue
			}
			if status == "unavailable" {
				out.Status[key] = status
				out.Partial = true
				continue
			}
			if status == "partial" {
				out.Partial = true
			}
			out.Status[key] = status
			successful++
			out.Results = fuseEvidence(out.Results, src, rows)
		}
	}
	if successful == 0 {
		return nil, apperrors.NewServiceUnavailableError("no requested retrieval source available")
	}
	sort.SliceStable(out.Results, func(i, j int) bool { return out.Results[i].Score > out.Results[j].Score })
	if err := s.verifyRetrieval(ctx, q, out); err != nil {
		return nil, err
	}
	if q.Rerank.IsEnabled() && len(out.Results) > 0 {
		cfg := readSetting[types.RetrievalConfig](ctx, s.settings, RetrievalConfigKey)
		model, source, e := resolveRerankModelID(ctx, s.modelService, q.Rerank.ModelID, cfg)
		if e != nil {
			return nil, e
		}
		threshold := cfg.GetEffectiveRerankThreshold()
		if q.Rerank.Threshold != nil {
			threshold = *q.Rerank.Threshold
		}
		diag := &types.RerankDiagnostics{ModelID: model, ModelSource: source, Threshold: threshold, EffectiveThreshold: threshold}
		pool := []*types.SearchResult{}
		byID := map[string]types.UnifiedHit{}
		for _, h := range out.Results[:min(len(out.Results), maxRetrievalPoolSize)] {
			pool = append(pool, &types.SearchResult{ID: h.ID, Content: h.Content, KnowledgeID: h.Doc, KnowledgeBaseID: h.KB, KnowledgeTitle: h.Title, Score: h.Score})
			byID[h.ID] = h
		}
		diag.CandidateCount = len(pool)
		limit := q.TopK
		if q.Rerank.TopK > 0 {
			limit = min(limit, q.Rerank.TopK)
		}
		ranked := s.rerankCandidates(ctx, model, q.Query, pool, threshold, limit, 0, diag)
		diag.ResultCount = len(ranked)
		out.Results = []types.UnifiedHit{}
		for _, row := range ranked {
			h := byID[row.ID]
			h.Score = row.Score
			out.Results = append(out.Results, h)
		}
		if q.Diagnostics {
			out.Rerank = diag
		}
		out.Status["rerank"] = string(diag.Outcome)
		if err := s.verifyRetrieval(ctx, q, out); err != nil {
			return nil, err
		}
	}
	out.Results = out.Results[:min(len(out.Results), q.TopK)]
	if !q.Diagnostics {
		for i := range out.Results {
			out.Results[i].Ranks = nil
			out.Results[i].Score = 0
		}
	}
	return out, ctx.Err()
}
