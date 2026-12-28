package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/utils"
)

// The schema and examples describe the same wire format. Stored graphs use GraphData.
type graphReply struct {
	Entities  []graphEntity `json:"entities"`
	Relations []graphEdge   `json:"relations"`
}
type graphEntity struct {
	Name       string   `json:"entity"`
	Attributes []string `json:"entity_attributes"`
}
type graphEdge struct {
	Source   string `json:"entity1"`
	Target   string `json:"entity2"`
	Relation string `json:"relation"`
}

var graphSchema = utils.GenerateSchema[graphReply]()

const graphProtocol = `Return only one JSON object with arrays "entities" and "relations". No Markdown or commentary.
Each entity has "entity" (a specific name) and "entity_attributes" (an array of factual strings).
Each directed relation has "entity1" (source name), "entity2" (target name), "relation" (relationship type). Use names, not IDs. Include all supported relationships, without inventing information or copying example facts. Preserve the source language. When nothing can be extracted return {"entities":[],"relations":[]}.`

func graphTags(input []string) []string {
	seen := map[string]bool{}
	var tags []string
	for _, tag := range input {
		tag = strings.TrimSpace(tag)
		if tag != "" && !seen[tag] {
			seen[tag] = true
			tags = append(tags, tag)
		}
	}
	return tags
}

// Replace legacy placeholders before appending business guidance, which may contain percentages.
func GraphTemplate(description string, cfg types.ExtractConfig) *types.PromptTemplateStructured {
	tags := graphTags(cfg.Tags)
	allowed := "any concise relationship type supported by the text and business instructions"
	if len(tags) > 0 {
		b, _ := json.Marshal(tags)
		allowed = string(b)
	}
	description = strings.NewReplacer("{{relation_types}}", allowed, "%s", allowed).Replace(description)
	t := &types.PromptTemplateStructured{Tags: tags, Description: types.AppendCustomPromptInstructions(description, cfg.CustomInstructions, "graph_extraction")}
	if strings.TrimSpace(cfg.Text) != "" && (len(cfg.Nodes) > 0 || len(cfg.Relations) > 0) {
		t.Examples = []types.GraphData{{Text: cfg.Text, Node: cfg.Nodes, Relation: cfg.Relations}}
	}
	return t
}

func graphAnswer(example types.GraphData, tags []string) (string, bool) {
	reply := graphReply{Entities: []graphEntity{}, Relations: []graphEdge{}}
	allowed := map[string]bool{}
	for _, v := range tags {
		allowed[v] = true
	}
	for _, n := range example.Node {
		if n == nil || strings.TrimSpace(n.Name) == "" {
			continue
		}
		reply.Entities = append(reply.Entities, graphEntity{strings.TrimSpace(n.Name), append([]string{}, n.Attributes...)})
	}
	for _, r := range example.Relation {
		if r == nil {
			continue
		}
		a, b, k := strings.TrimSpace(r.Node1), strings.TrimSpace(r.Node2), strings.TrimSpace(r.Type)
		if a != "" && b != "" && a != b && k != "" && (len(allowed) == 0 || allowed[k]) {
			reply.Relations = append(reply.Relations, graphEdge{a, b, k})
		}
	}
	data, _ := json.Marshal(reply)
	return string(data), len(reply.Entities)+len(reply.Relations) > 0
}

func (qa *QAPromptGenerator) System(_ context.Context) string {
	tags := qa.Template.Tags
	lines := []string{qa.Template.Description, graphProtocol}
	kind := "位于"
	if len(tags) > 0 {
		kind = tags[0]
		encoded, _ := json.Marshal(tags)
		lines = append(lines, "Use only these exact relation types: "+string(encoded))
	}
	lines = append(lines, qa.ExamplesHeading)
	for _, ex := range qa.Template.Examples {
		if answer, ok := graphAnswer(ex, tags); ok && strings.TrimSpace(ex.Text) != "" {
			lines = append(lines, qa.QuestionPrefix+strings.TrimSpace(ex.Text), qa.AnswerPrefix+answer)
		}
	}
	if lines[len(lines)-1] == qa.ExamplesHeading {
		ex := types.GraphData{Node: []*types.GraphNode{{Name: "A"}, {Name: "B"}}, Relation: []*types.GraphRelation{{Node1: "A", Node2: "B", Type: kind}}}
		answer, _ := graphAnswer(ex, tags)
		lines = append(lines, qa.QuestionPrefix+"A "+kind+" B", qa.AnswerPrefix+answer)
	}
	return strings.Join(lines, "\n")
}
