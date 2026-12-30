package service

import (
	"context"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"slices"
)

// Recheck all evidence, including edges that fell outside the final chunk Top K.
func (s *knowledgeBaseService) verifyRetrieval(ctx context.Context, q types.UnifiedQuery, out *types.UnifiedResult) error {
	fresh := access.WithPolicy(ctx, access.PermissionStore{DB: s.db}, policy.SearchExecute)
	fresh, scopes, err := s.retrievalScopes(fresh, q)
	if err != nil {
		return err
	}
	db := s.db.WithContext(fresh)
	changed := apperrors.NewConflictError("retrieval sources changed, retry the search")
	for _, r := range scopes {
		id := r.kb.ID
		ids := []string{}
		for _, h := range out.Results {
			if h.KB == id {
				ids = append(ids, h.ID)
			}
		}
		for _, path := range out.Paths {
			if path.KB != id {
				continue
			}
			if !r.kb.IsGraphEnabled() {
				return changed
			}
			for i, edge := range path.Edges {
				generation, e := graphBuild(db, id, edge.Document)
				if e != nil || generation == "" || generation != edge.Generation {
					return changed
				}
				ids = append(ids, edge.Chunks...)
				if i == 0 {
					continue
				}
				prev := path.Edges[i-1]
				if prev.Document == edge.Document {
					continue
				}
				from, to := prev.Target, edge.Source
				if prev.Reverse {
					from = prev.Source
				}
				if edge.Reverse {
					to = edge.Target
				}
				links, e := s.linkedEntities(fresh, r, &types.GraphNode{Name: from, KnowledgeID: prev.Document}, 10)
				if e != nil || !slices.Contains(links, mappedEntity{to, edge.Document}) {
					return changed
				}
			}
		}
		slices.Sort(ids)
		ids = slices.Compact(ids)
		current := map[string]types.UnifiedHit{}
		for batch := range slices.Chunk(ids, 400) {
			rows, e := r.chunks(db, batch)
			if e != nil || len(rows) != len(batch) {
				return changed
			}
			for k, v := range rows {
				current[k] = v
			}
		}
		for _, h := range out.Results {
			if h.KB == id && (current[h.ID].Revision != h.Revision || current[h.ID].Doc != h.Doc) {
				return changed
			}
		}
		for _, p := range out.Paths {
			if p.KB != id {
				continue
			}
			for _, edge := range p.Edges {
				for _, ref := range edge.Chunks {
					h := current[ref]
					if h.Doc != edge.Document || !slices.Contains(edge.Proofs, types.GraphEvidenceStamp(ref, h.Revision, h.Content)) {
						return changed
					}
				}
			}
		}
		for _, hit := range out.Pages {
			if hit.KB != id {
				continue
			}
			var p types.WikiPage
			if !r.kb.IsWikiEnabled() || db.Where("knowledge_base_id=? AND id=?", id, hit.ID).Take(&p).Error != nil {
				return changed
			}
			c, e := r.visiblePage(db, p)
			if e != nil || c == nil || hit.Fingerprint != c.hit.Fingerprint {
				return changed
			}
		}
	}
	return nil
}
