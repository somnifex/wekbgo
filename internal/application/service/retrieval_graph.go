package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/somnifex/wekbgo/internal/types"
	"slices"
	"time"
)

type stepReader interface {
	GraphSteps(context.Context, string, string, string, []string, types.PathOptions, int) ([]types.GraphStep, error)
}
type frontier struct {
	query, doc string
	seen       []string
	path       types.EvidencePath
}

func verifiedStep(step types.GraphStep, chunk map[string]types.UnifiedHit) bool {
	if len(step.Chunks) == 0 || len(step.Proofs) > 512 || step.From.KnowledgeID != step.To.KnowledgeID {
		return false
	}
	for _, refs := range [][]string{step.From.Chunks, step.To.Chunks, step.Chunks} {
		if len(refs) == 0 {
			return false
		}
		for _, id := range refs {
			if chunk[id].Doc != step.From.KnowledgeID || chunk[id].Doc == "" {
				return false
			}
		}
	}
	for _, id := range step.Chunks {
		h := chunk[id]
		if !slices.Contains(step.Proofs, types.GraphEvidenceStamp(id, h.Revision, h.Content)) {
			return false
		}
	}
	return true
}
func (s *knowledgeBaseService) pathRecall(ctx context.Context, r retrievalScope, q types.UnifiedQuery, out *types.UnifiedResult) ([]types.UnifiedHit, string, error) {
	graph, ok := s.graphEngine.(stepReader)
	if !ok || !r.kb.IsGraphEnabled() {
		return nil, "unavailable", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	starts := q.Graph.Starts
	if len(starts) == 0 {
		starts = []string{q.Query}
	}
	queue := []frontier{}
	for _, start := range starts {
		queue = append(queue, frontier{query: start})
	}
	active := map[string]string{}
	pool := map[string]types.UnifiedHit{}
	budget := 512
	found := []types.EvidencePath{}
	paths := map[string]bool{}
	for depth := 1; depth <= q.Graph.MaxHops && len(queue) > 0; depth++ {
		next := []frontier{}
		for _, f := range queue {
			if budget <= 0 {
				out.Truncated = true
				break
			}
			steps, e := graph.GraphSteps(ctx, r.kb.ID, f.query, f.doc, r.documents, q.Graph, budget)
			if e != nil {
				return nil, "", e
			}
			budget -= len(steps)
			if budget <= 0 {
				out.Truncated = true
			}
			ids := []string{}
			counts := map[string]int{}
			for _, step := range steps {
				for _, set := range [][]string{step.From.Chunks, step.To.Chunks, step.Chunks} {
					for _, id := range set {
						if len(ids)+len(pool) >= 512 {
							out.Truncated = true
							break
						}
						if _, ok := pool[id]; !ok && !slices.Contains(ids, id) {
							ids = append(ids, id)
						}
					}
				}
			}
			rows, e := r.chunks(s.db.WithContext(ctx), ids)
			if e != nil {
				return nil, "", e
			}
			for id, h := range rows {
				pool[id] = h
			}
			for _, step := range steps {
				doc := step.From.KnowledgeID
				if _, ok := active[doc]; !ok {
					generation, err := graphBuild(s.db.WithContext(ctx), r.kb.ID, doc)
					if err != nil {
						return nil, "", err
					}
					active[doc] = generation
				}
				if active[doc] == "" {
					continue
				}
				step.Proofs = buildProofs(step.Proofs, active[doc])
				slices.Sort(step.Chunks)
				counts[step.From.ID]++
				if counts[step.From.ID] > 10 || len(next) >= 20 {
					out.Truncated = true
					continue
				}
				if step.From.ID == step.To.ID || slices.Contains(f.seen, step.To.ID) || !verifiedStep(step, pool) {
					continue
				}
				if len(q.Graph.Starts) > 0 && depth == 1 && f.query != step.From.Name {
					continue
				}
				edge := types.EvidenceEdge{Generation: active[doc], Proofs: step.Proofs, Source: step.From.Name, Target: step.To.Name, Document: step.From.KnowledgeID, Relation: step.Relation, Chunks: step.Chunks, Reverse: step.Reverse}
				if step.Reverse {
					edge.Source, edge.Target = edge.Target, edge.Source
				}
				p := f.path
				if depth == 1 {
					p.Start = step.From.Name
					p.KB = r.kb.ID
				}
				p.Target = step.To.Name
				p.Edges = append(slices.Clone(p.Edges), edge)
				data, _ := json.Marshal(p.Edges)
				p.ID = fmt.Sprintf("%x", sha256.Sum256(data))
				if paths[p.ID] {
					continue
				}
				paths[p.ID] = true
				if q.Graph.Target == "" || p.Target == q.Graph.Target {
					found = append(found, p)
				}
				seen := append(slices.Clone(f.seen), step.From.ID, step.To.ID)
				next = append(next, frontier{query: p.Target, doc: step.To.KnowledgeID, path: p, seen: seen})
				if depth < q.Graph.MaxHops && budget > 0 {
					links, err := s.linkedEntities(ctx, r, step.To, min(10, budget))
					if err != nil {
						return nil, "", err
					}
					budget -= len(links)
					for _, link := range links {
						if len(next) >= 20 {
							out.Truncated = true
							break
						}
						next = append(next, frontier{query: link.Name, doc: link.Document, path: p, seen: seen})
					}
				}
			}
		}
		queue = next
	}
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	hits := []types.UnifiedHit{}
	count := 0
	for _, p := range found {
		if q.Graph.Intersection && !commonEndpoint(p, found, starts) {
			continue
		}
		if count >= q.Graph.MaxPaths {
			out.Truncated = true
			break
		}
		count++
		out.Paths = append(out.Paths, p)
		for _, edge := range p.Edges {
			for _, id := range edge.Chunks {
				hits = append(hits, pool[id])
			}
		}
	}
	return hits, "ok", nil
}
func commonEndpoint(p types.EvidencePath, found []types.EvidencePath, starts []string) bool {
	for _, start := range starts {
		ok := false
		for _, other := range found {
			if other.Start == start && other.Target == p.Target && other.Edges[len(other.Edges)-1].Document == p.Edges[len(p.Edges)-1].Document {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}
