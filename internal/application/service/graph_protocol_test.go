package service

import (
	"context"
	"testing"

	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/models/chat"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestGraphProtocol(t *testing.T) {
	for _, template := range []string{"types: %s", "types: {{relation_types}}"} {
		tpl := GraphTemplate(template, types.ExtractConfig{CustomInstructions: "保留30%浓度", Text: "输入"})
		prompt := NewQAPromptGenerator(NewFormater(), tpl).System(t.Context())
		for _, part := range []string{"30%浓度", "entity1", "entity2", "relations", "entity_attributes"} {
			require.Contains(t, prompt, part)
		}
		for _, part := range []string{"%s", "{{", "Q: 输入", "A: []", "%!"} {
			require.NotContains(t, prompt, part)
		}
	}
}

func TestGraphCompatibleAliases(t *testing.T) {
	f := NewFormater()
	for _, v := range []string{
		`{"data":{"entities":[{"entity":"A"}],"relations":[{"from":"A","to":"B","predicate":"R"}]}}`,
		`{"nodes":[{"id":"n1","name":"A","properties":{"k":42}},{"id":"n2","name":"B"}],"edges":[{"source":"n1","target":"n2","type":"R"}]}`,
		`[{"实体名称":"A"},{"源实体":"A","目标实体":"B","关系类型":"R"}]`,
	} {
		g, err := f.ParseGraph(t.Context(), v)
		require.NoError(t, err)
		require.Len(t, g.Node, 2)
		require.Equal(t, []*types.GraphRelation{{Node1: "A", Node2: "B", Type: "R"}}, g.Relation)
	}
	for _, v := range []string{`{"nodes":[{"name":"A"}],"edges":[{"source":"n1","target":"n2","type":"R"}]}`, `{"entities":[{"entity":"A"}],"relations":[{"unexpected":true}]}`, `{"foo":[]}`} {
		_, err := f.ParseGraph(t.Context(), v)
		require.ErrorIs(t, err, errGraphSchema)
		require.NotContains(t, err.Error(), "offset=-1")
	}
}

type graphSequence struct {
	graphExtractorChat
	calls int
	t     *testing.T
}

func (m *graphSequence) Chat(_ context.Context, messages []chat.Message, opt *chat.ChatOptions) (*types.ChatResponse, error) {
	m.calls++
	if m.calls == 1 {
		require.NotEmpty(m.t, opt.Format)
		return nil, &api.HTTPError{StatusCode: 400, Body: `{"error":{"param":"response_format","code":"unsupported_parameter"}}`}
	}
	require.Empty(m.t, opt.Format)
	content := `{"entities":[{"entity":"A"}],"relations":[{"entity1":"A","entity2":"B","relation":"X"}]}`
	if m.calls > 2 {
		require.Contains(m.t, messages[0].Content, "Correct")
		content = `{"edges":[{"source":"A","target":"B","type":"R"},{"source":"A","target":"B","type":"X"}]}`
	}
	return &types.ChatResponse{Content: content, FinishReason: "stop"}, nil
}

func TestGraphStructuredFallbackAndCorrection(t *testing.T) {
	m := &graphSequence{t: t}
	tpl := GraphTemplate("%s", types.ExtractConfig{Tags: []string{" R ", "R", ""}})
	require.Equal(t, []string{"R"}, tpl.Tags)
	e := NewExtractor(m, tpl)
	g, stats, err := e.ExtractWithStats(t.Context(), "A R B")
	require.NoError(t, err)
	require.Len(t, g.Relation, 1)
	require.Equal(t, 2, stats.Retries)
	require.Equal(t, 1, stats.RelationsRejected)
	require.Equal(t, 2, stats.RelationsDetected)
}
