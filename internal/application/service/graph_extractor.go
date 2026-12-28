package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/somnifex/wekbgo/internal/logger"
	modelapi "github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/models/chat"
	"github.com/somnifex/wekbgo/internal/types"
)

// IsLengthFinishReason reports whether a provider ended a response because its
// completion-token budget was exhausted.
func IsLengthFinishReason(reason string) bool {
	switch strings.ToLower(strings.TrimSpace(reason)) {
	case "length", "max_tokens", "max_output_tokens":
		return true
	default:
		return false
	}
}

const entityExtractionMaxTokens = 8192

// ErrModelDeclined marks an LLM response that is prose rather than the
// requested structured output.
var ErrModelDeclined = errors.New("model output is prose, not extractable structured content")

func modelStoppedOnItsOwn(reason string) bool {
	r := strings.ToLower(strings.TrimSpace(reason))
	return r != "" && r != types.FinishReasonIncomplete && !IsLengthFinishReason(r)
}

// Keep the original cause available to errors.Is/As, but never format the
// provider body in the user-facing error, task queue or processing span.
type graphTaskError struct {
	cause error
}

func (e graphTaskError) Error() string { return graphErrorSummary(e.cause) }
func (e graphTaskError) Unwrap() error { return e.cause }

func graphErrorSummary(err error) string {
	var upstream *modelapi.HTTPError
	if errors.As(err, &upstream) {
		return fmt.Sprintf("graph request failed: http_status=%d body_bytes=%d", upstream.StatusCode, len(upstream.Body))
	}
	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		return fmt.Sprintf("failed to parse JSON content (offset=%d)", syntaxErr.Offset)
	}
	return fmt.Sprintf("graph extraction failed: error_type=%T", err)
}

func safeFinishReason(reason string) string {
	switch r := strings.ToLower(strings.TrimSpace(reason)); r {
	case "", "stop", "length", "max_tokens", "max_output_tokens", types.FinishReasonIncomplete, "tool_calls", "content_filter", "network_error", "sensitive":
		return r
	default:
		return "other"
	}
}

// Extractor is a struct for extracting entities and relationships from text.
type Extractor struct {
	chat     chat.Chat
	formater *Formater
	template *types.PromptTemplateStructured
	chatOpt  *chat.ChatOptions
}

// NewExtractor creates a new extractor.
func NewExtractor(
	chatModel chat.Chat,
	template *types.PromptTemplateStructured,
) Extractor {
	think := false
	return Extractor{
		chat:     chatModel,
		formater: NewFormater(),
		template: template,
		chatOpt: &chat.ChatOptions{
			Temperature: 0.3,
			MaxTokens:   entityExtractionMaxTokens,
			Thinking:    &think,
		},
	}
}

// Extract extracts entities from content.
func (e *Extractor) Extract(ctx context.Context, content string) (*types.GraphData, error) {
	generator := NewQAPromptGenerator(e.formater, e.template)
	modelCtx := types.WithLLMCallMetadata(ctx, "entity_extraction", "")
	response, err := e.chat.Chat(modelCtx, generator.Render(ctx, content), e.chatOpt)
	if err != nil {
		logger.Errorf(ctx, "graph extraction chat failed: %s", graphErrorSummary(err))
		return nil, graphTaskError{cause: err}
	}
	if response == nil {
		return nil, errors.New("graph extraction returned an empty response")
	}
	graph, err := e.formater.parseGraph(ctx, response.Content, response.FinishReason)
	if err != nil {
		reason := safeFinishReason(response.FinishReason)
		declined := errors.Is(err, ErrModelDeclined)
		logger.Errorf(ctx, "graph extraction parse failed: finish_reason=%q content_bytes=%d has_fence=%t syntax_offset=%d declined=%t",
			reason, len(response.Content), strings.Contains(response.Content, "```"), syntaxOffset(err), declined)
		if !modelStoppedOnItsOwn(response.FinishReason) {
			if declined {
				// An interrupted prose prefix is not a refusal. Let the queue retry it.
				return nil, fmt.Errorf("graph extraction stopped before JSON (finish_reason=%q)", reason)
			}
			return nil, fmt.Errorf("graph extraction truncated (finish_reason=%q): %w", reason, err)
		}
		return nil, err
	}
	return graph, nil
}

func (e *Extractor) RemoveUnknownRelation(ctx context.Context, graph *types.GraphData) {
	if graph == nil {
		return
	}
	tags := make(map[string]bool)
	if e.template != nil {
		for _, tag := range e.template.Tags {
			tags[tag] = true
		}
	}
	relations := make([]*types.GraphRelation, 0, len(graph.Relation))
	ignored := 0
	for _, relation := range graph.Relation {
		if relation != nil && tags[relation.Type] {
			relations = append(relations, relation)
		} else {
			ignored++
		}
	}
	if ignored > 0 {
		logger.Infof(ctx, "Ignored %d unknown graph relation(s)", ignored)
	}
	graph.Relation = relations
}

// QAPromptGenerator generates extraction prompts.
type QAPromptGenerator struct {
	Formater        *Formater
	Template        *types.PromptTemplateStructured
	ExamplesHeading string
	QuestionHeading string
	QuestionPrefix  string
	AnswerPrefix    string
}

// NewQAPromptGenerator creates a new QA prompt generator.
func NewQAPromptGenerator(formater *Formater, template *types.PromptTemplateStructured) *QAPromptGenerator {
	return &QAPromptGenerator{
		Formater:        formater,
		Template:        template,
		ExamplesHeading: "# Examples",
		QuestionHeading: "# Question",
		QuestionPrefix:  "Q: ",
		AnswerPrefix:    "A: ",
	}
}

// System generates a system prompt.
func (qa *QAPromptGenerator) System(ctx context.Context) string {
	promptLines := []string{}
	if len(qa.Template.Tags) == 0 {
		promptLines = append(promptLines, qa.Template.Description)
	} else {
		tags, _ := json.Marshal(qa.Template.Tags)
		promptLines = append(promptLines, fmt.Sprintf(qa.Template.Description, string(tags)))
	}
	if len(qa.Template.Examples) > 0 {
		promptLines = append(promptLines, qa.ExamplesHeading)
		for _, example := range qa.Template.Examples {
			promptLines = append(promptLines, fmt.Sprintf("%s%s", qa.QuestionPrefix, strings.TrimSpace(example.Text)))
			answer, err := qa.Formater.formatExtraction(example.Node, example.Relation)
			if err != nil {
				return ""
			}
			promptLines = append(promptLines, fmt.Sprintf("%s%s", qa.AnswerPrefix, answer))
			promptLines = append(promptLines, "")
		}
	}
	return strings.Join(promptLines, "\n")
}

// User generates a user prompt.
func (qa *QAPromptGenerator) User(ctx context.Context, question string) string {
	return strings.Join([]string{
		qa.QuestionHeading,
		fmt.Sprintf("%s%s", qa.QuestionPrefix, question),
		qa.AnswerPrefix,
	}, "\n")
}

// Render renders messages for chat completion.
func (qa *QAPromptGenerator) Render(ctx context.Context, question string) []chat.Message {
	return []chat.Message{
		{Role: "system", Content: qa.System(ctx)},
		{Role: "user", Content: qa.User(ctx, question)},
	}
}

// FormatType defines extraction serialization format.
type FormatType string

const (
	FormatTypeJSON FormatType = "json"
	FormatTypeYAML FormatType = "yaml"
)

// Formater formats and parses extracted graph entities/relations.
type Formater struct {
	attributeSuffix string
	formatType      FormatType
	useFences       bool
	nodePrefix      string
	relationSource  string
	relationTarget  string
	relationPrefix  string
}

// NewFormater creates a new Formater.
func NewFormater() *Formater {
	return &Formater{
		attributeSuffix: "_attributes",
		formatType:      FormatTypeJSON,
		useFences:       true,
		nodePrefix:      "entity",
		relationSource:  "entity1",
		relationTarget:  "entity2",
		relationPrefix:  "relation",
	}
}

func (f *Formater) formatExtraction(nodes []*types.GraphNode, relations []*types.GraphRelation) (string, error) {
	items := make([]map[string]interface{}, 0)
	for _, node := range nodes {
		item := map[string]interface{}{f.nodePrefix: node.Name}
		if len(node.Attributes) > 0 {
			item[fmt.Sprintf("%s%s", f.nodePrefix, f.attributeSuffix)] = node.Attributes
		}
		items = append(items, item)
	}
	for _, relation := range relations {
		items = append(items, map[string]interface{}{
			f.relationSource: relation.Node1,
			f.relationTarget: relation.Node2,
			f.relationPrefix: relation.Type,
		})
	}
	formattedBytes, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return "", err
	}
	formatted := string(formattedBytes)
	if f.useFences {
		formatted = fmt.Sprintf("```%s\n%s\n```", f.formatType, strings.TrimSpace(formatted))
	}
	return formatted, nil
}

func (f *Formater) parseGraph(ctx context.Context, text, finishReason string) (*types.GraphData, error) {
	items, err := f.parseOutput(ctx, text, finishReason)
	if err != nil {
		return nil, err
	}
	graph := &types.GraphData{}
	if len(items) == 0 {
		return graph, nil
	}
	for _, group := range items {
		if name, ok := asGraphString(group[f.nodePrefix]); ok {
			node := &types.GraphNode{Name: name}
			raw := group[f.nodePrefix+f.attributeSuffix]
			attrs, _ := raw.([]any)
			if attr, ok := raw.(string); ok {
				attrs = []any{attr}
			}
			for _, attr := range attrs {
				if text, ok := asGraphString(attr); ok {
					node.Attributes = append(node.Attributes, text)
				}
			}
			graph.Node = append(graph.Node, node)
			continue
		}
		a, _ := asGraphString(group[f.relationSource])
		b, _ := asGraphString(group[f.relationTarget])
		kind, _ := asGraphString(group[f.relationPrefix])
		graph.Relation = append(graph.Relation, &types.GraphRelation{Node1: a, Node2: b, Type: kind})
	}
	f.rebuildGraph(ctx, graph)
	return graph, nil
}

func asGraphString(value any) (string, bool) {
	if value == nil {
		return "", false
	}
	switch v := value.(type) {
	case string:
		v = strings.TrimSpace(v)
		return v, v != ""
	case json.Number:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	default:
		return "", false
	}
}

type graphJSONError struct {
	cause  error
	offset int
}

func (e graphJSONError) Error() string {
	return fmt.Sprintf("failed to parse JSON content (offset=%d)", e.offset)
}
func (e graphJSONError) Unwrap() error { return e.cause }

func syntaxOffset(err error) int {
	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		return int(syntaxErr.Offset)
	}
	return -1
}

func (f *Formater) extractGraphItems(ctx context.Context, parsed any) ([]map[string]any, error) {
	var items []any
	switch value := parsed.(type) {
	case nil:
		return nil, errors.New("content must be a list of extractions or a dict")
	case map[string]any:
		var ok bool
		items, ok = f.unwrapGraphMap(value)
		if !ok {
			return nil, fmt.Errorf("unsupported graph object: fields=%d", len(value))
		}
	case []any:
		items = value
	default:
		return nil, fmt.Errorf("expected list or dict, got %T", parsed)
	}
	result := make([]map[string]any, 0, len(items))
	skipped := 0
	for _, item := range items {
		group, ok := item.(map[string]any)
		if !ok || !f.isGraphItemMap(group) {
			skipped++
			continue
		}
		result = append(result, group)
	}
	if len(result) == 0 && skipped > 0 {
		return nil, errors.New("no valid graph extraction item found")
	}
	if skipped > 0 {
		logger.Warnf(ctx, "graph extraction: skipped %d invalid item(s), kept %d", skipped, len(result))
	}
	return result, nil
}

func (f *Formater) isGraphItemMap(group map[string]any) bool {
	if _, ok := asGraphString(group[f.nodePrefix]); ok {
		return true
	}
	a, ok1 := asGraphString(group[f.relationSource])
	b, ok2 := asGraphString(group[f.relationTarget])
	_, ok3 := asGraphString(group[f.relationPrefix])
	return ok1 && ok2 && ok3 && a != b
}

func (f *Formater) unwrapGraphMap(group map[string]any) ([]any, bool) {
	if len(group) == 0 {
		return nil, true
	}
	for key, value := range group {
		if strings.EqualFold(key, "error") && value != nil && value != "" && value != false {
			return nil, false
		}
	}
	// A malformed record must not be mistaken for an empty wrapper simply
	// because it has an empty entity_attributes array.
	for _, key := range []string{f.nodePrefix, f.relationSource, f.relationTarget, f.relationPrefix} {
		if _, ok := group[key]; ok {
			return []any{group}, true
		}
	}
	var merged []any
	hasArray, nested := false, false
	for _, key := range sortedKeys(group) {
		switch v := group[key].(type) {
		case []any:
			hasArray = true
			merged = append(merged, v...)
		case map[string]any:
			nested = nested || len(v) > 0
		}
	}
	return merged, hasArray && (len(merged) > 0 || !nested)
}

func (f *Formater) rebuildGraph(_ context.Context, graph *types.GraphData) {
	nodes := make([]*types.GraphNode, 0, len(graph.Node))
	nodeMap := make(map[string]*types.GraphNode)
	type attributeKey struct{ node, value string }
	attributesSeen := make(map[attributeKey]bool)
	for _, node := range graph.Node {
		if node == nil {
			continue
		}
		node.Name = strings.TrimSpace(node.Name)
		if node.Name == "" {
			continue
		}
		attrs := node.Attributes
		existing := nodeMap[node.Name]
		if existing == nil {
			existing = node
			existing.Attributes = make([]string, 0, len(attrs))
			nodeMap[node.Name] = existing
			nodes = append(nodes, existing)
		}
		for _, attr := range attrs {
			attr = strings.TrimSpace(attr)
			key := attributeKey{node.Name, attr}
			if attr != "" && !attributesSeen[key] {
				attributesSeen[key] = true
				existing.Attributes = append(existing.Attributes, attr)
			}
		}
	}
	relations := make([]*types.GraphRelation, 0, len(graph.Relation))
	type relationKey struct{ node1, node2, kind string }
	seen := make(map[relationKey]struct{})
	for _, relation := range graph.Relation {
		if relation == nil {
			continue
		}
		relation.Node1 = strings.TrimSpace(relation.Node1)
		relation.Node2 = strings.TrimSpace(relation.Node2)
		relation.Type = strings.TrimSpace(relation.Type)
		if relation.Node1 == "" || relation.Node2 == "" || relation.Type == "" || relation.Node1 == relation.Node2 {
			continue
		}
		key := relationKey{relation.Node1, relation.Node2, relation.Type}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		for _, endpoint := range []string{relation.Node1, relation.Node2} {
			if _, ok := nodeMap[endpoint]; !ok {
				node := &types.GraphNode{Name: endpoint, Attributes: []string{}}
				nodes = append(nodes, node)
				nodeMap[endpoint] = node
			}
		}
		relations = append(relations, relation)
	}
	*graph = types.GraphData{Node: nodes, Relation: relations}
}
