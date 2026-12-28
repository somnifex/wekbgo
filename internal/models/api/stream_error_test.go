package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/models/api/anthropicmessages"
	"github.com/somnifex/wekbgo/internal/models/api/googlegenai"
	"github.com/somnifex/wekbgo/internal/models/api/openaicompletions"
	"github.com/somnifex/wekbgo/internal/models/api/openairesponses"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/utils"
	"github.com/stretchr/testify/require"
)

type errorStreamClient interface {
	ChatStream(context.Context, []api.Message, *api.Options) (<-chan types.StreamResponse, error)
}

type streamErrorTransport struct{ body io.Reader }

func (t streamErrorTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(t.body)}, nil
}

type streamReadError struct{ err error }

func (r streamReadError) Read([]byte) (int, error) { return 0, r.err }

func TestStreamLogsExcludeContentAndErrors(t *testing.T) {
	var logs bytes.Buffer
	log := logrus.New()
	log.SetOutput(&logs)
	ctx := context.WithValue(t.Context(), types.LoggerContextKey, logrus.NewEntry(log))
	stream := api.NewStreamAssembler(ctx, "test")
	frames := make(chan types.StreamResponse, 8)
	stream.Process(frames, api.Delta{Reasoning: "private-reasoning", Content: "private-answer"})
	stream.Fail(frames, errors.New("private-stream-error"))
	provider := &api.HTTPError{StatusCode: 429, Body: `{"error":{"code":"rate_limit","message":"private-title"}}`}
	log.Warn(api.ErrorLogSummary(provider))
	log.Warn(api.ErrorLogSummary(&api.TransportError{Op: "send", Err: errors.New("private-transport")}))
	require.Contains(t, provider.Body, "private-title")
	for _, marker := range []string{"First reasoning", "First content", "len=", "elapsed_ms=", "Stream read error", "http_status=429", "code=rate_limit", "body_bytes=", "cause_type="} {
		require.Contains(t, logs.String(), marker)
	}
	require.NotContains(t, logs.String(), "private-")
}

func TestStructuredStreamErrors(t *testing.T) {
	t.Setenv("SSRF_WHITELIST", "127.0.0.1")
	utils.ResetSSRFWhitelistForTest()
	t.Cleanup(utils.ResetSSRFWhitelistForTest)
	protocols := []struct {
		name      string
		newClient func(api.Endpoint) errorStreamClient
		envelope  func(api.StreamErrorDetails) any
		tool      string
	}{
		{"completions", func(e api.Endpoint) errorStreamClient {
			return openaicompletions.New(openaicompletions.Config{Endpoint: e, Settings: api.DefaultOpenAICompletions()})
		},
			func(e api.StreamErrorDetails) any { return map[string]any{"error": e} }, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call1","type":"function","function":{"name":"search","arguments":"{"}}]}}]}`},
		{"responses_failed", func(e api.Endpoint) errorStreamClient {
			return openairesponses.New(openairesponses.Config{Endpoint: e, Settings: api.DefaultOpenAIResponses()})
		},
			func(e api.StreamErrorDetails) any {
				return map[string]any{"type": "response.failed", "response": map[string]any{"error": e}}
			}, `data: {"type":"response.output_item.added","item":{"type":"function_call","id":"item1","call_id":"call1","name":"search","arguments":""}}`},
		{"responses_error", func(e api.Endpoint) errorStreamClient {
			return openairesponses.New(openairesponses.Config{Endpoint: e, Settings: api.DefaultOpenAIResponses()})
		},
			func(e api.StreamErrorDetails) any { return map[string]any{"type": "error", "error": e} }, `data: {"type":"response.output_item.added","item":{"type":"function_call","id":"item1","call_id":"call1","name":"search","arguments":""}}`},
		{"google", func(e api.Endpoint) errorStreamClient {
			return googlegenai.New(googlegenai.Config{Endpoint: e, Settings: api.DefaultGoogleGenerativeAI()})
		},
			func(e api.StreamErrorDetails) any { return map[string]any{"error": e} }, `data: {"candidates":[{"content":{"parts":[{"functionCall":{"id":"call1","name":"search","args":{}}}]}}]}`},
		{"anthropic", func(e api.Endpoint) errorStreamClient {
			return anthropicmessages.New(anthropicmessages.Config{Endpoint: e, Settings: api.DefaultAnthropicMessages()})
		},
			func(e api.StreamErrorDetails) any { return map[string]any{"type": "error", "error": e} }, `data: {"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"call1","name":"search","input":{}}}`},
	}
	cases := []struct {
		name    string
		details api.StreamErrorDetails
		class   string
	}{
		{"rate_limit", api.StreamErrorDetails{Message: "neutral", Status: 429, Code: "rate_limit_exceeded", Type: "rate_limit_error", Param: "model"}, api.StreamErrorRateLimit},
		{"auth", api.StreamErrorDetails{Message: "neutral", Status: 401, Code: "invalid_api_key", Type: "authentication_error", Param: "key"}, api.StreamErrorPermanent},
		{"permission", api.StreamErrorDetails{Message: "neutral", Status: "PERMISSION_DENIED", Code: 403, Type: "permission_error", Param: "model"}, api.StreamErrorPermanent},
		{"invalid_request", api.StreamErrorDetails{Message: "neutral", Status: 422, Code: "invalid_request", Type: "invalid_request_error", Param: "messages"}, api.StreamErrorPermanent},
		{"google_rate", api.StreamErrorDetails{Message: "neutral", Status: "RESOURCE_EXHAUSTED", Code: 429}, api.StreamErrorRateLimit},
		{"overload", api.StreamErrorDetails{Message: "neutral", Type: "overloaded_error"}, api.StreamErrorTransient},
		{"budget_overrides_429", api.StreamErrorDetails{Message: "neutral", Status: 429, Code: "insufficient_quota"}, api.StreamErrorPermanent},
		{"unknown_message_is_not_classification", api.StreamErrorDetails{Message: "rate_limit 429 timeout", Code: "unknown"}, api.StreamErrorPermanent},
		{"no_message", api.StreamErrorDetails{Code: "rate_limit_exceeded"}, api.StreamErrorRateLimit},
	}
	for _, protocol := range protocols {
		t.Run(protocol.name, func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					payload, err := json.Marshal(protocol.envelope(tc.details))
					require.NoError(t, err)
					client := protocol.newClient(api.Endpoint{BaseURL: "http://127.0.0.1", Model: "test", Client: &http.Client{Transport: streamErrorTransport{strings.NewReader("data: " + string(payload) + "\n\n")}}})
					stream, err := client.ChatStream(t.Context(), []api.Message{{Role: "user", Content: "hi"}}, nil)
					require.NoError(t, err)
					var frames []types.StreamResponse
					for frame := range stream {
						frames = append(frames, frame)
					}
					require.Len(t, frames, 1)
					frame := frames[0]
					require.Equal(t, types.ResponseTypeError, frame.ResponseType)
					require.Equal(t, tc.class, frame.ErrorClass)
					require.Equal(t, tc.details.StatusCode(), frame.ErrorStatus)
					require.EqualValues(t, tc.details.Status, frame.ErrorProviderStatus)
					require.EqualValues(t, tc.details.Code, frame.ErrorCode)
					require.Equal(t, tc.details.Type, frame.ErrorType)
					require.Equal(t, tc.details.Param, frame.ErrorParam)
				})
			}
			for _, withTool := range []bool{false, true} {
				t.Run(map[bool]string{false: "first_frame_timeout", true: "tool_timeout"}[withTool], func(t *testing.T) {
					var body io.Reader = streamReadError{context.DeadlineExceeded}
					if withTool {
						body = io.MultiReader(strings.NewReader(protocol.tool+"\n\n"), body)
					}
					client := protocol.newClient(api.Endpoint{BaseURL: "http://127.0.0.1", Model: "test", Client: &http.Client{Transport: streamErrorTransport{body}}})
					stream, err := client.ChatStream(t.Context(), []api.Message{{Role: "user", Content: "hi"}}, nil)
					require.NoError(t, err)
					var last types.StreamResponse
					for last = range stream {
					}
					require.Equal(t, api.StreamErrorTransient, last.ErrorClass)
					require.Equal(t, types.FinishReasonIncomplete, last.FinishReason)
					if withTool {
						require.NotEmpty(t, last.ToolCalls)
					}
				})
			}
		})
	}
}
