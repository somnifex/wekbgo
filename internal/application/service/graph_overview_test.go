package service

import (
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestGraphOverviewPairs(t *testing.T) {
	a, b, c := &types.GraphNode{ID: "a", KnowledgeID: "d"}, &types.GraphNode{ID: "b", KnowledgeID: "d"}, &types.GraphNode{ID: "c", KnowledgeID: "d"}
	g := &types.GraphData{Node: []*types.GraphNode{a, b, c}, Relation: []*types.GraphRelation{{SourceID: "a", TargetID: "b", Type: "x"}, {SourceID: "c", TargetID: "b", Type: "y"}}}
	ids := map[string][]string{"a": {"1"}, "b": {"2"}, "c": {"2"}}
	sources := map[string]types.GraphSearchSourceChunk{"1": {KnowledgeID: "d"}, "2": {KnowledgeID: "d"}}
	limit := types.GraphSearchRequest{MaxNodes: 2, MaxSourceChunks: 1}
	require.Equal(t, []*types.GraphNode{c, b, a}, prioritizePairs(g, ids, sources, limit))
	limit.MaxSourceChunks = 2
	g.Relation[0].Type = " <nil> "
	require.Equal(t, []*types.GraphNode{c, b, a}, prioritizePairs(g, ids, sources, limit))
	g.Relation[0].Type = "x"
	require.Equal(t, g.Node, prioritizePairs(g, ids, sources, limit))
	delete(sources, "1")
	require.Equal(t, []*types.GraphNode{c, b, a}, prioritizePairs(g, ids, sources, limit))
}
