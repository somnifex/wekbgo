package neo4j

import (
	"context"
	"fmt"
	"github.com/neo4j/neo4j-go-driver/v6/neo4j"
	"github.com/somnifex/wekbgo/internal/types"
)

// GraphSteps restricts both endpoints to one KB and document. A continuation is exact.
func (n *Neo4jRepository) GraphSteps(ctx context.Context, kb, query, doc string, docs []string, opt types.PathOptions, limit int) ([]types.GraphStep, error) {
	if n.driver == nil {
		return nil, fmt.Errorf("graph unavailable")
	}
	label, err := n.graphSearchLabel(types.NameSpace{KnowledgeBase: kb})
	if err != nil {
		return nil, err
	}
	session := n.driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)
	stmt := `MATCH (n:` + label + `) WHERE ($all OR n.kg IN $docs) AND
 (($doc='' AND (n.name CONTAINS $query OR $query CONTAINS n.name)) OR (n.kg=$doc AND n.name=$query))
 WITH n ORDER BY CASE WHEN n.name=$query THEN 0 ELSE 1 END,size(n.name) DESC,n.name,n.kg LIMIT 5
 CALL (n) {
 MATCH (n)-[r]-(m:` + label + `) WHERE m.kg=n.kg AND ` + validRelationType + ` AND
 ($anyType OR type(r) IN $types) AND ($dir='both' OR ($dir='out' AND startNode(r)=n) OR ($dir='in' AND endNode(r)=n))
 RETURN r,m ORDER BY type(r),m.name LIMIT 11 }
 RETURN ` + graphSearchProjection("n") + ` AS n, ` + graphSearchProjection("m") + ` AS m,
 type(r) AS relation,startNode(r)<>n AS reversed,r.chunks[..513] AS chunks,r.proofs[..513] AS proofs
 ORDER BY n.name,n.kg,type(r),m.name LIMIT $limit`
	rows, e := session.Run(ctx, stmt, map[string]any{"query": query, "doc": doc, "docs": docs, "all": len(docs) == 0, "anyType": len(opt.Relations) == 0, "types": opt.Relations, "dir": opt.Direction, "limit": limit})
	if e != nil {
		return nil, e
	}
	steps, _, err := readStepBatch(ctx, rows)
	return steps, err
}
func readStepBatch(ctx context.Context, rows neo4j.Result) ([]types.GraphStep, string, error) {
	var next string
	steps := []types.GraphStep{}
	for rows.Next(ctx) {
		rec := rows.Record()
		if v, ok := rec.Get("cursor"); ok {
			next, _ = v.(string)
		}
		from, e := decodeGraphSearchProjection(rec, "n")
		if e != nil {
			return nil, "", e
		}
		to, e := decodeGraphSearchProjection(rec, "m")
		if e != nil {
			return nil, "", e
		}
		step := types.GraphStep{From: from, To: to}
		if v, ok := rec.Get("entityType"); ok {
			from.EntityType, _ = v.(string)
		}
		if v, ok := rec.Get("aliases"); ok {
			if a, valid := v.([]any); valid {
				for _, alias := range a {
					if x, ok := alias.(string); ok {
						from.Aliases = append(from.Aliases, x)
					}
				}
			}
		}
		step.Relation, _, e = neo4j.GetRecordValue[string](rec, "relation")
		if e != nil {
			return nil, "", e
		}
		step.Reverse, _, e = neo4j.GetRecordValue[bool](rec, "reversed")
		if e != nil {
			return nil, "", e
		}
		for key, dest := range map[string]*[]string{"chunks": &step.Chunks, "proofs": &step.Proofs} {
			v, _ := rec.Get(key)
			items, _ := v.([]any)
			for _, item := range items {
				str, _ := item.(string)
				*dest = append(*dest, str)
			}
		}
		steps = append(steps, step)
	}
	return steps, next, rows.Err()
}

// Page by the document/name key. A high-degree entity is checked with the
// streaming reader below, independently of the interactive traversal limits.
func (n *Neo4jRepository) ListAssociationEntities(ctx context.Context, kb, doc, after string, limit int) ([]string, error) {
	if n.driver == nil || doc == "" || limit < 1 || limit > 100 {
		return nil, fmt.Errorf("invalid association source")
	}
	label, err := n.graphSearchLabel(types.NameSpace{KnowledgeBase: kb})
	if err != nil {
		return nil, err
	}
	session := n.driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)
	res, err := session.Run(ctx, "MATCH (n:"+label+") WHERE n.kg=$doc AND n.name>$after RETURN DISTINCT n.name AS name ORDER BY name LIMIT $limit", map[string]any{"doc": doc, "after": after, "limit": limit})
	if err != nil {
		return nil, err
	}
	var names []string
	for res.Next(ctx) {
		name, _, err := neo4j.GetRecordValue[string](res.Record(), "name")
		if err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, res.Err()
}
func (n *Neo4jRepository) AssociationEvidence(ctx context.Context, kb, doc string, names []string, after string) ([]types.GraphStep, string, error) {
	if n.driver == nil || doc == "" || len(names) == 0 || len(names) > 100 {
		return nil, "", fmt.Errorf("invalid association evidence request")
	}
	label, err := n.graphSearchLabel(types.NameSpace{KnowledgeBase: kb})
	if err != nil {
		return nil, "", err
	}
	session := n.driver.NewSession(ctx, neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead})
	defer session.Close(ctx)
	stmt := `MATCH (n:` + label + `)-[r]-(m:` + label + `) WHERE n.kg=$doc AND m.kg=$doc AND n.name IN $names AND ` + validRelationType + `
 WITH n,r,m,elementId(r)+'/'+elementId(n) AS cursor WHERE cursor>$after
 RETURN ` + graphSearchProjection("n") + ` AS n,` + graphSearchProjection("m") + ` AS m, n.entity_type AS entityType,n.aliases AS aliases,
 type(r) AS relation,startNode(r)<>n AS reversed,r.chunks[..513] AS chunks,r.proofs[..513] AS proofs,cursor ORDER BY cursor LIMIT 100`
	res, err := session.Run(ctx, stmt, map[string]any{"doc": doc, "names": names, "after": after})
	if err != nil {
		return nil, "", err
	}
	steps, next, err := readStepBatch(ctx, res)
	if len(steps) < 100 {
		next = ""
	}
	return steps, next, err
}
