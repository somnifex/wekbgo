package service

import (
	"unicode/utf8"

	"github.com/somnifex/wekbgo/internal/types"
)

// Reserve both endpoints before spending the remaining budget on isolated entities.
// The common projection still validates every source and reports truncation.
func prioritizePairs(graph *types.GraphData, eligible map[string][]string, sources map[string]types.GraphSearchSourceChunk, limit types.GraphSearchRequest) []*types.GraphNode {
	valid := map[string]*types.GraphNode{}
	for _, n := range graph.Node {
		if n == nil || len(eligible[n.ID]) == 0 {
			continue
		}
		valid[n.ID] = n
		for _, id := range eligible[n.ID] {
			if sources[id].KnowledgeID != n.KnowledgeID {
				delete(valid, n.ID)
				break
			}
		}
	}
	ordered := make([]*types.GraphNode, 0, len(graph.Node))
	selected := map[string]bool{}
	used := map[string]bool{}
	for _, edge := range graph.Relation {
		if edge == nil || !validGraphType(edge.Type) || utf8.RuneCountInString(edge.Type) > 128 {
			continue
		}
		a, b := valid[edge.SourceID], valid[edge.TargetID]
		if a == nil || b == nil || a.KnowledgeID != b.KnowledgeID {
			continue
		}
		pair := []*types.GraphNode{a}
		if a.ID != b.ID {
			pair = append(pair, b)
		}
		extra := map[string]bool{}
		count := len(ordered)
		for _, n := range pair {
			if selected[n.ID] {
				continue
			}
			count++
			for _, id := range eligible[n.ID] {
				if !used[id] {
					extra[id] = true
				}
			}
		}
		if count > limit.MaxNodes || len(used)+len(extra) > limit.MaxSourceChunks {
			continue
		}
		for _, n := range pair {
			if !selected[n.ID] {
				ordered = append(ordered, n)
				selected[n.ID] = true
			}
		}
		for id := range extra {
			used[id] = true
		}
	}
	for _, n := range graph.Node {
		if n != nil && !selected[n.ID] {
			ordered = append(ordered, n)
		}
	}
	return ordered
}
