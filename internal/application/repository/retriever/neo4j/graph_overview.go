package neo4j

import (
	"context"

	"github.com/neo4j/neo4j-go-driver/v6/neo4j"
	"github.com/somnifex/wekbgo/internal/types"
)

// Rank only the bounded sample. A hub can cite hundreds of chunks and exhaust
// the evidence budget before a single complete relationship reaches the UI.
func readOverview(ctx context.Context, tx neo4j.ManagedTransaction, label string, out *types.GraphSearchCandidates) error {
	seen := map[string]bool{}
	rows, err := tx.Run(ctx, `MATCH (n:`+label+`)-[r]->(m:`+label+`)
 WHERE n.kg = m.kg AND n.name IS NOT NULL AND m.name IS NOT NULL
 AND `+validRelationType+`
 AND 0 < size(n.chunks) <= $sources AND 0 < size(m.chunks) <= $sources
 WITH n,r,m LIMIT $limit
 WITH n,r,m ORDER BY size(n.chunks) + size(m.chunks), elementId(r)
 RETURN `+graphSearchProjection("n")+` AS n, `+graphSearchProjection("m")+` AS m,
 elementId(r) AS id, elementId(n) AS source_id, elementId(m) AS target_id, substring(type(r),0,129) AS type
`, map[string]any{"limit": types.GraphSearchMaxRows + 1, "sources": types.GraphOverviewMaxSources})
	if err != nil {
		return err
	}
	if err = readGraphEdges(ctx, rows, out, seen); err != nil {
		return err
	}
	// Include a separate sample so a graph containing only isolated nodes is browsable.
	nodes, err := tx.Run(ctx, `MATCH (n:`+label+`) WHERE n.kg IS NOT NULL AND n.name IS NOT NULL
 WITH n LIMIT $limit RETURN `+graphSearchProjection("n")+` AS n`, map[string]any{"limit": types.GraphSearchMaxSeeds + 1})
	if err != nil {
		return err
	}
	for i := 0; nodes.Next(ctx); i++ {
		if i == types.GraphSearchMaxSeeds {
			out.TruncationReasons = append(out.TruncationReasons, "candidate_seeds")
			continue
		}
		node, err := decodeGraphSearchProjection(nodes.Record(), "n")
		if err != nil {
			return err
		}
		if !seen[node.ID] {
			seen[node.ID] = true
			out.Graph.Node = append(out.Graph.Node, node)
		}
	}
	return nodes.Err()
}
