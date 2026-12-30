package neo4j

import (
	"context"
	"fmt"
	"github.com/neo4j/neo4j-go-driver/v6/neo4j"
	"github.com/somnifex/wekbgo/internal/types"
	"golang.org/x/sync/semaphore"
	"hash/maphash"
	"strings"
)

// Bound the lock set. Each writer holds only one stripe, including overlapping batches.
var graphWriteSeed = maphash.MakeSeed()
var graphWrites = func() (slots [256]*semaphore.Weighted) {
	for i := range slots {
		slots[i] = semaphore.NewWeighted(1)
	}
	return
}()

func lockGraph(ctx context.Context, ns types.NameSpace) (func(), error) {
	slot := graphWrites[maphash.Comparable(graphWriteSeed, ns)%uint64(len(graphWrites))]
	if err := slot.Acquire(ctx, 1); err != nil {
		return nil, err
	}
	return func() { slot.Release(1) }, nil
}

// Each directed relationship is emitted once. APOC commits inner transactions
// independently, so resume by matching the remaining entities on each retry.
const graphDeleteQuery = `CALL apoc.periodic.iterate($match, $action,
 {batchSize: 1000, parallel: false, retries: 3, params: {knowledge_id: $knowledge_id}})
 YIELD failedBatches, failedOperations, wasTerminated, errorMessages
 RETURN failedBatches, failedOperations, wasTerminated, errorMessages`

func (n *Neo4jRepository) DelGraph(ctx context.Context, namespaces []types.NameSpace) error {
	if n.driver == nil {
		return nil
	}
	seen := make(map[types.NameSpace]bool, len(namespaces))
	for _, ns := range namespaces {
		if ns.KnowledgeBase == "" || ns.Knowledge == "" {
			return fmt.Errorf("missing graph document scope")
		}
	}
	session := n.driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite})
	defer session.Close(ctx)
	for _, ns := range namespaces {
		if seen[ns] {
			continue
		}
		seen[ns] = true
		if err := n.deleteDocumentGraph(ctx, session, ns); err != nil {
			return err
		}
	}
	return nil
}
func (n *Neo4jRepository) deleteDocumentGraph(ctx context.Context, session neo4j.Session, ns types.NameSpace) error {
	release, err := lockGraph(ctx, ns)
	if err != nil {
		return err
	}
	defer release()
	label := n.documentLabels(ns)
	_, err = session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (any, error) {
		for _, stage := range []struct{ name, match, action string }{
			{"relationships", "MATCH (n:" + label + " {kg:$knowledge_id})-[r]->(m:" + label + " {kg:$knowledge_id}) RETURN r", "DELETE r"},
			{"nodes", "MATCH (n:" + label + " {kg:$knowledge_id}) RETURN n", "DELETE n"},
		} {
			if e := runGraphDeleteBatches(ctx, tx, graphDeleteQuery, map[string]any{"match": stage.match, "action": stage.action, "knowledge_id": ns.Knowledge}); e != nil {
				return nil, fmt.Errorf("failed to delete %s: %w", stage.name, e)
			}
		}
		return nil, nil
	})
	return err
}
func (n *Neo4jRepository) documentLabels(ns types.NameSpace) string {
	labels := n.Labels(ns)
	for i, v := range labels {
		labels[i] = "`" + strings.ReplaceAll(v, "`", "``") + "`"
	}
	return strings.Join(labels, ":")
}

// APOC error keys can contain queries, parameters and internal addresses.
func graphDeleteReason(raw any) string {
	messages, _ := raw.(map[string]any)
	reason := "batch_error"
	for msg := range messages {
		msg = strings.ToLower(msg)
		switch {
		case strings.Contains(msg, "deadlock") || strings.Contains(msg, "forseticlient"):
			return "deadlock"
		case strings.Contains(msg, "still has relationships"):
			reason = "remaining_relationships"
		case strings.Contains(msg, "timeout"):
			reason = "timeout"
		}
	}
	return reason
}
