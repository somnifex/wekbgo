package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestModelStructuredOutput(t *testing.T) {
	const escaped = `{"summary":"他说\"潮汐\"，路径 C:\\资料"}`
	require.Equal(t, escaped, repairObjectQuotes(escaped))
	quoted, err := parseDocumentSummaryOutput(`{"summary":"他说"潮汐"，随后离开。"}`)
	require.NoError(t, err)
	require.Equal(t, `他说"潮汐"，随后离开。`, quoted.Summary)

	for _, bad := range []string{
		`{"summary":"truncated`, `{"summary":"abc"`, `["x"`, `"abc`, `}`, `]`,
		`["x""y"]`, `["x" "y"]`, `["x" 1 "y"]`, `["x"1 "y"]`,
		`["x" true "y"]`, `["x"true "y"]`, `["x" {"a":1} "y"]`,
		`{"x":"abc" "y":"def"}`, `{"x":"abc" 1 "y"}`, `{"a"b":"c"}`, `["a"b"]`,
	} {
		require.Equal(t, bad, repairObjectQuotes(bad), "repairObjectQuotes(%q)", bad)
		require.Equal(t, bad, cleanLLMJSON(bad), "cleanLLMJSON(%q)", bad)
	}
	for _, sample := range []string{
		`{"items":["俗称"快排"","复杂度"O(n log n)""]}`,
		`["称为"潮汐""]`,
	} {
		repaired := repairObjectQuotes(sample)
		require.NotEqual(t, sample, repaired)
		require.True(t, json.Valid([]byte(repaired)), repaired)
	}
	result, err := parseDocumentSummaryOutput(`{"summary":"a "quote" here"}`)
	require.NoError(t, err)
	require.Equal(t, `a "quote" here`, result.Summary)
	for _, reason := range []string{"incomplete", "network_error", "sensitive", "content_filter"} {
		_, err = validateSummaryOutput(&types.ChatResponse{Content: "fragment", FinishReason: reason})
		require.Error(t, err)
	}
	require.True(t, responseFormatUnsupported(&api.HTTPError{StatusCode: 400, Body: "response_format not supported"}))
	require.False(t, responseFormatUnsupported(&api.HTTPError{StatusCode: 400, Body: "schema invalid"}))
	require.False(t, responseFormatUnsupported(errors.New("unsupported response_format")))
	require.False(t, transientFailure(context.Background(), api.ErrBudget))
	require.False(t, transientFailure(context.Background(), &api.HTTPError{StatusCode: 401}))
	require.True(t, transientFailure(context.Background(), &api.HTTPError{StatusCode: 429}))
}

func TestStructuredReplyRepairBoundaries(t *testing.T) {
	for _, bad := range []string{`{"summary":"abc" "topics":["a"]}`, `{"summary":"abc","topics":["1""2"]}`, `{"summary":"abc","topics":["x"true "y"]}`, `{"summary":"abc"`} {
		_, err := parseDocumentSummaryOutput(bad)
		require.ErrorIs(t, err, errSummaryOutputNotParsable, bad)
	}
	for _, bad := range []string{`["x"null "y"]`, `["x"-1.25e3 "y"]`, `["x"[1] "y"]`, `["x"false "y"]`, `{"summary":"abc\`} {
		require.Equal(t, bad, cleanLLMJSON(bad))
	}
	src := "\uFEFF```json\n[\"型号 \"600\" 系列\",\"说明 { \"正文\r\n换行\t结束\"。\",\"行\\\n尾\"]\n```"
	var got []string
	require.NoError(t, json.Unmarshal([]byte(cleanLLMJSON(src)), &got))
	require.Equal(t, []string{`型号 "600" 系列`, "说明 { \"正文\r\n换行\t结束\"。", "行\n尾"}, got)
}

func FuzzRepairJSONStrings(f *testing.F) {
	for _, seed := range []string{
		`{"summary":"hello"}`, `{"summary":"他说"潮汐""}`, `["x""y"]`,
		`{"summary":"abc"`, "", "   ", "\uFEFF[]", `["x"1 "y"]`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, src string) {
		out := repairJSONStrings(src, true)
		if json.Valid([]byte(src)) {
			require.Equal(t, src, out)
		}
		require.True(t, out == src || json.Valid([]byte(out)), "%q -> %q", src, out)
		require.Equal(t, out, repairJSONStrings(out, true))
	})
}
