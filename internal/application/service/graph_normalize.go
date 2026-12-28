package service

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/somnifex/wekbgo/internal/logger"
)

var (
	errGraphSchema    = errors.New("graph response does not match the entity and relation schema")
	errGraphEmpty     = errors.New("empty graph response")
	errGraphTruncated = errors.New("graph extraction truncated")
	graphNodeID       = regexp.MustCompile(`(?i)^(?:n|node|e|entity)[_-]?[0-9]+$`)
)

func graphField(m map[string]any, names ...string) any {
	for _, key := range names {
		if v, ok := m[key]; ok {
			return v
		}
	}
	return nil
}
func graphValue(m map[string]any, names ...string) string {
	v, _ := asGraphString(graphField(m, names...))
	return v
}

type graphRecord struct {
	fields map[string]any
	edge   bool
}

// Only unwrap known graph envelopes. Never salvage a child from an error response.
func graphRecords(parsed any, nested bool) ([]graphRecord, error) {
	var records []graphRecord
	add := func(items []any, edge bool) {
		for _, item := range items {
			m, _ := item.(map[string]any)
			records = append(records, graphRecord{m, edge})
		}
	}
	switch v := parsed.(type) {
	case []any:
		add(v, false)
	case map[string]any:
		if len(v) == 0 {
			return nil, nil
		}
		for k, item := range v {
			if strings.EqualFold(k, "error") && item != nil && item != false && item != "" {
				return nil, errGraphSchema
			}
		}
		if inner, ok := v["data"]; ok && !nested && len(v) == 1 {
			return graphRecords(inner, true)
		}
		wrapped := false
		for _, key := range []string{"entities", "nodes", "extractions", "items", "实体", "relations", "relationships", "edges", "关系"} {
			raw, exists := v[key]
			if !exists {
				continue
			}
			list, ok := raw.([]any)
			if !ok {
				return nil, errGraphSchema
			}
			wrapped = true
			add(list, key == "relations" || key == "relationships" || key == "edges" || key == "关系")
		}
		if !wrapped {
			records = append(records, graphRecord{v, false})
		}
	default:
		return nil, errGraphSchema
	}
	return records, nil
}

func graphAttributes(m map[string]any) []any {
	var attrs []any
	if kind := graphValue(m, "entity_type", "type", "label", "实体类型"); kind != "" {
		attrs = append(attrs, "类型："+kind)
	}
	switch v := graphField(m, "entity_attributes", "attributes", "properties", "属性").(type) {
	case []any:
		attrs = append(attrs, v...)
	case string:
		attrs = append(attrs, v)
	case map[string]any:
		for _, k := range sortedKeys(v) {
			if val, ok := asGraphString(v[k]); ok {
				attrs = append(attrs, k+"："+val)
			}
		}
	}
	return attrs
}

func (f *Formater) extractGraphItems(ctx context.Context, parsed any) ([]map[string]any, error) {
	records, err := graphRecords(parsed, false)
	if err != nil {
		return nil, err
	}
	var result []map[string]any
	ids := map[string]string{}
	names := map[string]bool{}
	var edges []map[string]any
	for _, row := range records {
		m := row.fields
		if row.edge || graphField(m, "entity1", "entity2", "relation", "source", "target", "from", "to", "head", "tail", "subject", "object", "node1", "node2", "源实体", "目标实体", "predicate", "relationship", "relation_type", "关系类型") != nil {
			edges = append(edges, m)
			continue
		}
		name := graphValue(m, "entity", "name", "entity_name", "实体", "实体名称")
		if name == "" {
			f.stats.Rejected++
			continue
		}
		names[name] = true
		if id := graphValue(m, "id", "entity_id"); id != "" {
			if old, ok := ids[id]; ok && old != name {
				return nil, errGraphSchema
			}
			ids[id] = name
		}
		result = append(result, map[string]any{"entity": name, "entity_attributes": graphAttributes(m)})
	}
	resolve := func(key string) string {
		if name, ok := ids[key]; ok {
			if names[key] && key != name {
				return ""
			}
			return name
		}
		if !names[key] && (graphNodeID.MatchString(key) || len(ids) > 0) {
			return ""
		}
		return key
	}
	f.stats.RelationsDetected = len(edges)
	for _, m := range edges {
		a := resolve(graphValue(m, "entity1", "source", "from", "head", "subject", "node1", "源实体"))
		b := resolve(graphValue(m, "entity2", "target", "to", "tail", "object", "node2", "目标实体"))
		kind := graphValue(m, "relation", "relationship", "relation_type", "predicate", "type", "关系类型", "关系")
		if a == "" || b == "" || a == b || kind == "" || len(f.allowed) > 0 && !f.allowed[kind] {
			f.stats.RelationsRejected++
			f.stats.Rejected++
			continue
		}
		result = append(result, map[string]any{"entity1": a, "entity2": b, "relation": kind})
	}
	if len(records) > 0 && len(result) == 0 || len(edges) > 0 && f.stats.RelationsRejected == len(edges) {
		return nil, errGraphSchema
	}
	if f.stats.Rejected > 0 {
		logger.Warnf(ctx, "graph extraction: skipped %d invalid item(s), kept %d", f.stats.Rejected, len(result))
	}
	return result, nil
}
