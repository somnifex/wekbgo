package neo4j

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/neo4j/neo4j-go-driver/v6/neo4j"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"
)

// Use the same disposable APOC instance as TestGraphSourceIsolationIntegration.
func TestOverlappingGraphDeleteIntegration(t *testing.T) {
	uri := os.Getenv("WEKBGO_NEO4J_TEST_URI")
	if uri == "" {
		t.Skip("requires a disposable Neo4j with APOC")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	driver, err := neo4j.NewDriver(uri, neo4j.NoAuth())
	require.NoError(t, err)
	defer driver.Close(ctx)
	repo := NewNeo4jRepository(driver).(*Neo4jRepository)
	kb := fmt.Sprintf("delete_%d", time.Now().UnixNano())
	a := types.NameSpace{KnowledgeBase: kb, Knowledge: "hub"}
	b := types.NameSpace{KnowledgeBase: kb, Knowledge: "peer"}
	guard := types.NameSpace{KnowledgeBase: kb + "_other", Knowledge: "hub"}
	all := []types.NameSpace{a, b, guard}
	defer func() { require.NoError(t, repo.DelGraph(ctx, all)) }()
	query := func(ns types.NameSpace, q string) int64 {
		t.Helper()
		res, err := neo4j.ExecuteQuery(ctx, driver, fmt.Sprintf(q, repo.documentLabels(ns)), map[string]any{"doc": ns.Knowledge}, neo4j.EagerResultTransformer)
		require.NoError(t, err)
		return res.Records[0].Values[0].(int64)
	}
	for _, ns := range all {
		require.Equal(t, int64(1100), query(ns, `WITH 1 AS unused CREATE (h:%[1]s {kg:$doc,name:'hub'}) WITH h UNWIND range(1,1100) AS i CREATE (leaf:%[1]s {kg:$doc,name:toString(i)}) CREATE (h)-[:LINK]->(leaf) CREATE (leaf)-[:LINK]->(h) RETURN count(leaf)`))
	}
	count := func(ns types.NameSpace) int64 { return query(ns, `MATCH (n:%s {kg:$doc}) RETURN count(n)`) }
	require.Equal(t, int64(2200), query(a, `MATCH (n:%s {kg:$doc})-[r]->() RETURN count(r)`))
	require.Equal(t, int64(1), query(guard, "MATCH (n:%s {kg:$doc,name:'hub'})-[r]->(m {name:'1'}) SET r.chunks=['old','current'],r.proofs=['gen/old:2:abc','gen/current:1:def'] RETURN count(r)"))
	require.NoError(t, repo.RemoveGraphChunk(ctx, guard, "old"))
	require.Equal(t, int64(1), query(guard, "MATCH (n:%s {kg:$doc,name:'hub'})-[r]->(m {name:'1'}) WHERE r.chunks=['current'] AND r.proofs=['gen/current:1:def'] RETURN count(r)"))
	var group errgroup.Group
	for _, batch := range [][]types.NameSpace{{a, b, a}, {b, a}, {a}} {
		group.Go(func() error { return repo.DelGraph(ctx, batch) })
	}
	require.NoError(t, group.Wait())
	require.Zero(t, count(a))
	require.Zero(t, count(b))
	require.Equal(t, int64(1101), count(guard))
	require.NoError(t, repo.DelGraph(ctx, []types.NameSpace{a, b}))
}
