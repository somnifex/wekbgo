package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/models/chat"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

type graphExtractorChat struct {
	response *types.ChatResponse
	err      error
}

func (m graphExtractorChat) Chat(context.Context, []chat.Message, *chat.ChatOptions) (*types.ChatResponse, error) {
	return m.response, m.err
}
func (m graphExtractorChat) ChatStream(context.Context, []chat.Message, *chat.ChatOptions) (<-chan types.StreamResponse, error) {
	return nil, nil
}
func (m graphExtractorChat) GetModelName() string { return "test" }
func (m graphExtractorChat) GetModelID() string   { return "test" }

func TestParseGraphRepairsMalformedStrings(t *testing.T) {
	// Exercise the reported object-value error before the separate array case.
	input := `[{"entity1":"A","entity2":"型号"600"","relation":"属于"},{"entity":"规定","entity_attributes":["第"6"条细则"]}]`
	var parsed any
	err := json.Unmarshal([]byte(input), &parsed)
	var syntaxErr *json.SyntaxError
	require.ErrorAs(t, err, &syntaxErr)
	require.Contains(t, err.Error(), "invalid character '6' after object key:value pair")
	graph, err := NewFormater().ParseGraph(t.Context(), input)
	require.NoError(t, err)
	require.Equal(t, "规定", graph.Node[0].Name)
	require.Equal(t, []string{`第"6"条细则`}, graph.Node[0].Attributes)
	require.Equal(t, []*types.GraphRelation{{Node1: "A", Node2: `型号"600"`, Type: "属于"}}, graph.Relation)
	require.Len(t, graph.Node, 3)
}

func TestParseGraphCandidateSelectionAndErrors(t *testing.T) {
	f := NewFormater()
	cases := []struct {
		name string
		text string
		want string
		bad  bool
	}{
		{"empty prose then graph", "说明：无内容返回 []。\n[{\"entity\":\"A\"}]", "A", false},
		{"empty prose and incomplete graph", "无内容 []\n[{\"entity\":\"A", "", true},
		{"truncated outer list", `[{"entity":"A"},{"entity":"B","entity_att`, "", true},
		{"fenced truncated list", "```json\n[{\"entity\":\"A\"", "", true},
		{"plain prose brackets", "无法抽取 [1][2]，这是目录", "", true},
		{"plain prose braces", "无法抽取 {目录} 内容", "", true},
		{"fenced JSON graph", "```json\n[{\"entity\":\"B\"}]\n```", "B", false},
		{"non-graph wrapper", `{"items":[{"foo":"bar"}]}`, "", true},
		{"error wrapper", `{"error":"rate limit"}`, "", true},
		{"null error with graph", `{"error":null,"entities":[{"entity":"A"}]}`, "A", false},
		{"wrapper with scalar metadata empty", `{"nodes":[],"relations":[],"summary":"none"}`, "", false},
		{"missing relation type", `[{"entity1":"A","entity2":"B"}]`, "", true},
		{"null entity", `[{"entity":null}]`, "", true},
		{"large numeric entity", `[{"entity":12345678901234567890}]`, "12345678901234567890", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			graph, err := f.ParseGraph(t.Context(), tc.text)
			if tc.bad {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			if tc.want == "" {
				require.Empty(t, graph.Node)
			} else {
				require.Contains(t, graph.Node, &types.GraphNode{Name: tc.want, Attributes: []string{}})
			}
		})
	}
}

func TestParseGraphEnvelopes(t *testing.T) {
	for _, text := range []string{
		"\uFEFF[{\"entity\":\"A\"}]",
		"注：[详见附录\n[{\"entity\":\"A\"}]",
		`[1] {"debug":true} [{"entity":"A"}]`,
		"```text\n[{\"entity\":\"wrong\"}]\n```\n```json\n[{\"entity\":\"A\"}]\n```",
		"```json\n[]\n```\n```json\n[{\"entity\":\"A\"}]\n```",
		"```json\n[{\"entity\":\"A\"}]",
		`{"extractions":[{"entity":"A"}]}`,
	} {
		g, err := NewFormater().ParseGraph(t.Context(), text)
		require.NoError(t, err, text)
		require.Len(t, g.Node, 1)
		require.Equal(t, "A", g.Node[0].Name)
	}
	for _, text := range []string{`[]`, `{}`, `{"extractions":[]}`, `{"count":0,"entities":[],"relations":[]}`} {
		g, err := NewFormater().ParseGraph(t.Context(), text)
		require.NoError(t, err)
		require.NotNil(t, g)
		require.Empty(t, g.Node)
		require.Empty(t, g.Relation)
	}
	for _, text := range []string{`{"data":{"data":{"entities":[{"entity":"A"}]}}}`, `{"entity":" ","entity_attributes":[]}`, `{"entity":{"name":"A"}}`, `{"entity1":"A","entity2":"B","relation":{}}`} {
		_, err := NewFormater().ParseGraph(t.Context(), text)
		require.Error(t, err)
		require.NotErrorIs(t, err, ErrModelDeclined)
	}
	g, err := NewFormater().ParseGraph(t.Context(), `{"entities":[{"entity":" A ","entity_attributes":[null,{},["x"]," ",true,42,"42"]},{"entity":"A","entity_attributes":" attr "}],"relations":[{"entity1":"A","entity2":" B ","relation":" R "},{"entity1":"B","entity2":"C","relation":null}]}`)
	require.NoError(t, err)
	require.Len(t, g.Node, 2)
	require.Equal(t, []string{"true", "42", "attr"}, g.Node[0].Attributes)
	require.Equal(t, []*types.GraphRelation{{Node1: "A", Node2: "B", Type: "R"}}, g.Relation)
	g, err = NewFormater().ParseGraph(t.Context(), "```json\n[{\"entity\":\"A\",\"entity_attributes\":[\"```go\nx()\n```\"]}]\n```")
	require.NoError(t, err)
	require.Equal(t, []string{"```go\nx()\n```"}, g.Node[0].Attributes)
	g, err = NewFormater().ParseGraph(t.Context(), `说明：[{"entity":"第"编号]六"条"}]`)
	require.NoError(t, err)
	require.Equal(t, `第"编号]六"条`, g.Node[0].Name)
}

func TestParseGraphRebuildNormalizesAndDeduplicates(t *testing.T) {
	f := NewFormater()
	graph := &types.GraphData{
		Node: []*types.GraphNode{
			{Name: " A ", Attributes: []string{" x ", "x", ""}},
			{Name: "A", Attributes: []string{"y", "x"}},
		},
		Relation: []*types.GraphRelation{
			{Node1: "A", Node2: "C", Type: " <NiL> "},
			{Node1: "C", Node2: "D", Type: "nil"},
			{Node1: "C", Node2: "D", Type: "NULL"},
			{Node1: " A ", Node2: "B", Type: " R "},
			{Node1: "A", Node2: "B", Type: "R"},
			{Node1: "B", Node2: "A", Type: "R"},
			{Node1: "A", Node2: "A", Type: "R"},
		},
	}
	f.rebuildGraph(t.Context(), graph)
	require.Len(t, graph.Node, 2)
	require.Equal(t, "A", graph.Node[0].Name)
	require.Equal(t, []string{"x", "y"}, graph.Node[0].Attributes)
	require.Equal(t, "B", graph.Node[1].Name)
	require.NotNil(t, graph.Node[1].Attributes)
	require.Len(t, graph.Relation, 2)
	require.Equal(t, "A", graph.Relation[0].Node1)
	require.Equal(t, "B", graph.Relation[0].Node2)
}

func TestGraphExtractorErrorClassificationAndPrivacy(t *testing.T) {
	for _, tc := range []struct {
		name     string
		content  string
		finish   string
		declined bool
	}{
		{"prose stop", "I cannot extract this", " STOP ", true},
		{"prose missing reason", "I cannot extract this", "", false},
		{"prose interrupted", "I cannot extract this", " Incomplete ", false},
		{"prose max tokens", "I cannot extract this", "max_tokens", false},
		{"prose max output", "I cannot extract this", "MAX_OUTPUT_TOKENS", false},
		{"prose filter", "I cannot extract this", "content_filter", true},
		{"prose tool", "I cannot extract this", "tool_calls", true},
		{"empty", "  \n  ", "stop", false},
		{"citation only", "[1]", "stop", true},
		{"directory", "{目录}", "stop", true},
		{"unsupported JSON", `{"debug":true}`, "stop", false},
		{"unknown array", `[{"debug":true}]`, "stop", false},
		{"truncated after prose", `无记录时返回 []。结果：[{"entity":"A"},{`, "stop", false},
		{"bad trailing comma", `[{"entity":"A"},]`, "stop", false},
		{"missing comma", `[{"entity":"A"}{"entity":"B"}]`, "stop", false},
		{"truncated after fence", "```json\n[{\"entity\":\"A\"},", "stop", false},
		{"incomplete outer", `[{"entity":"A"},{"entity":"B`, "stop", false},
		{"no partial salvage", `前言 [{"entity":"A"}]`, "Length", false},
		{"prose length", "I cannot extract this", "length", false},
		{"prose with brackets stop", "Unable to extract [1][2]", "stop", true},
		{"bad fenced JSON", "```json\n[broken\n```", "stop", false},
		{"truncated list", `[{"entity":"A"`, "length", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := graphExtractorChat{response: &types.ChatResponse{Content: tc.content, FinishReason: tc.finish}}
			extractor := NewExtractor(model, &types.PromptTemplateStructured{})
			_, err := extractor.Extract(t.Context(), "private input")
			if tc.declined {
				require.ErrorIs(t, err, ErrModelDeclined)
			} else {
				require.Error(t, err)
				require.NotErrorIs(t, err, ErrModelDeclined)
			}
		})
	}

	const sentinel = "SECRET_DOC_SENTINEL"
	model := graphExtractorChat{err: &api.HTTPError{StatusCode: 400, Body: sentinel}}
	extractor := NewExtractor(model, &types.PromptTemplateStructured{})
	_, err := extractor.Extract(t.Context(), "private input")
	require.Error(t, err)
	require.NotContains(t, err.Error(), sentinel)
	require.NotContains(t, err.Error(), "API request failed")
	require.ErrorIs(t, err, model.err)
}

func TestParseGraphSyntaxErrorChain(t *testing.T) {
	_, err := NewFormater().ParseGraph(t.Context(), `[{"entity":"A"`)
	require.Error(t, err)
	var syntaxErr *json.SyntaxError
	require.ErrorAs(t, err, &syntaxErr)
	require.Greater(t, syntaxErr.Offset, int64(0))
	require.NotContains(t, err.Error(), "entity")
}

func TestParseGraphDeclinedDoesNotExposeContent(t *testing.T) {
	const secret = "SECRET_DOC_SENTINEL"
	f := NewFormater()
	_, err := f.ParseGraph(t.Context(), secret+" is not JSON")
	require.ErrorIs(t, err, ErrModelDeclined)
	require.NotContains(t, err.Error(), secret)
	require.Contains(t, err.Error(), "content_bytes=")
}

func TestGraphExtractorTaskPrivacy(t *testing.T) {
	const secret = "SECRET_DOC_SENTINEL"
	ctx := t.Context()
	var logs bytes.Buffer
	app := logger.GetLogger(ctx).Logger
	defer app.SetLevel(app.GetLevel())
	defer logger.SetOutput(app.Out)
	logger.SetLogLevel(logger.LevelInfo)
	logger.SetOutput(&logs)

	for _, model := range []graphExtractorChat{
		{err: &api.HTTPError{StatusCode: 400, Body: `{"error":{"code":"` + secret + `","message":"` + secret + `"}}`}},
		{err: fmt.Errorf("%s: %w", secret, context.DeadlineExceeded)},
		{response: &types.ChatResponse{Content: `[{"entity":"` + secret + `"},{"entity":"`, FinishReason: "length"}},
	} {
		db := recoverySQLite(t)
		tracker := NewSpanTracker(repository.NewKnowledgeSpanRepository(db))
		_, attempt, err := tracker.OpenAttempt(ctx, "doc", "")
		require.NoError(t, err)
		require.NotNil(t, tracker.BeginStage(ctx, "doc", attempt, types.StagePostProcess, nil))
		graph := &graphReceipt{}
		svc := ChunkExtractService{db: db, modelService: graphModels{model: model}, graphEngine: graph, spanTracker: tracker,
			template: &types.PromptTemplateStructured{}, chunkRepo: repository.NewChunkRepository(db),
			knowledgeRepo: repository.NewKnowledgeRepository(db), knowledgeBaseRepo: repository.NewKnowledgeBaseRepository(db)}
		payload, err := json.Marshal(types.ExtractChunkPayload{KnowledgeID: "doc", KnowledgeBaseID: "kb", ChunkID: "old", ModelID: "s", Attempt: attempt})
		require.NoError(t, err)
		err = svc.Handle(ctx, asynq.NewTask(types.TypeChunkExtract, payload))
		require.Error(t, err)
		require.NotErrorIs(t, err, ErrModelDeclined)
		require.NotContains(t, err.Error(), secret)
		require.Empty(t, graph.sources)
		if model.err != nil {
			require.ErrorIs(t, err, model.err)
		} else {
			var syntax *json.SyntaxError
			require.ErrorAs(t, err, &syntax)
			require.Contains(t, err.Error(), `finish_reason="length"`)
		}
		var span types.KnowledgeProcessingSpan
		require.NoError(t, db.Where("error_code = ?", "GRAPH_EXTRACT_FAILED").First(&span).Error)
		require.NotEmpty(t, span.ErrorMessage)
		require.NotContains(t, span.ErrorMessage+span.ErrorDetail, secret)
	}
	for _, text := range []string{secret, `[{"` + secret + `":"` + secret + `"},{"entity":"A"}]`, `{"items":[{"key":"` + secret + `"}]}`} {
		e := NewExtractor(graphExtractorChat{response: &types.ChatResponse{Content: text, FinishReason: "stop"}}, &types.PromptTemplateStructured{})
		_, err := e.Extract(ctx, secret)
		if err != nil {
			require.NotContains(t, err.Error(), secret)
		}
		e.RemoveUnknownRelation(ctx, &types.GraphData{Relation: []*types.GraphRelation{{Type: secret}}})
	}
	require.Contains(t, logs.String(), "syntax_offset=")
	require.Contains(t, logs.String(), "http_status=400")
	require.NotContains(t, logs.String(), secret)
}
