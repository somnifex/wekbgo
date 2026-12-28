package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/models/chat"
	"github.com/somnifex/wekbgo/internal/models/governance"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/somnifex/wekbgo/internal/utils"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fallbackStreamChat struct {
	frames        []types.StreamResponse
	err           error
	calls         int
	cancel        context.CancelFunc
	waitForCancel bool
}

func (*fallbackStreamChat) GetModelID() string   { return "fake" }
func (*fallbackStreamChat) GetModelName() string { return "fake" }
func (*fallbackStreamChat) Chat(context.Context, []chat.Message, *chat.ChatOptions) (*types.ChatResponse, error) {
	return nil, errors.New("unexpected non-stream call")
}

func (c *fallbackStreamChat) ChatStream(ctx context.Context, _ []chat.Message, _ *chat.ChatOptions) (<-chan types.StreamResponse, error) {
	c.calls++
	if c.cancel != nil {
		c.cancel()
	}
	if c.err != nil {
		return nil, c.err
	}
	ch := make(chan types.StreamResponse, len(c.frames))
	for _, frame := range c.frames {
		ch <- frame
	}
	if c.waitForCancel {
		go func() { <-ctx.Done(); close(ch) }()
	} else {
		close(ch)
	}
	return ch, nil
}

func TestModelStreamFallback(t *testing.T) {
	db := recoverySQLite(t)
	ledger := governance.New(db)
	policy, err := ledger.Policy(t.Context())
	require.NoError(t, err)
	failure := func(class string, status int) types.StreamResponse {
		return types.StreamResponse{ResponseType: types.ResponseTypeError, Content: "neutral error", Done: true, FinishReason: types.FinishReasonIncomplete, ErrorClass: class, ErrorStatus: status}
	}
	rate := failure(api.StreamErrorRateLimit, 429)
	permanent := failure(api.StreamErrorPermanent, 401)
	invalid := failure(api.StreamErrorPermanent, 422)
	canceled := failure(api.StreamErrorCanceled, 0)
	timeout := failure(api.StreamErrorTransient, 0)
	budget := failure(api.StreamErrorPermanent, 429)
	budget.ErrorCode = "insufficient_quota"
	incomplete := types.StreamResponse{ResponseType: types.ResponseTypeAnswer, Done: true, FinishReason: types.FinishReasonIncomplete, ErrorClass: api.StreamErrorTransient}
	toolError := rate
	toolError.ToolCalls = []types.LLMToolCall{{ID: "tool", Function: types.FunctionCall{Name: "search"}}}
	hiddenTool := incomplete
	hiddenTool.OutputStarted = true
	answer := types.StreamResponse{ResponseType: types.ResponseTypeAnswer, Content: "partial"}
	thinking := types.StreamResponse{ResponseType: types.ResponseTypeThinking, Content: "partial"}
	tool := types.StreamResponse{ResponseType: types.ResponseTypeToolCall, Data: map[string]any{"tool_call_id": "tool"}}
	for _, tc := range []struct {
		name     string
		frames   []types.StreamResponse
		err      error
		fallback bool
		failures int
	}{
		{"first_auth", []types.StreamResponse{permanent}, nil, false, 0},
		{"first_invalid_request", []types.StreamResponse{invalid}, nil, false, 0},
		{"first_rate_limit", []types.StreamResponse{rate}, nil, true, 1},
		{"first_timeout", []types.StreamResponse{timeout}, nil, true, 1},
		{"first_incomplete", []types.StreamResponse{incomplete}, nil, true, 1},
		{"first_empty_eof", nil, nil, true, 1},
		{"first_canceled", []types.StreamResponse{canceled}, nil, false, 0},
		{"first_budget", []types.StreamResponse{budget}, nil, false, 0},
		{"first_unknown", []types.StreamResponse{failure("", 0)}, nil, false, 0},
		{"tool_error_pinned", []types.StreamResponse{toolError}, nil, false, 1},
		{"hidden_tool_pinned", []types.StreamResponse{hiddenTool}, nil, false, 1},
		{"answer_then_rate_limit", []types.StreamResponse{answer, rate}, nil, false, 1},
		{"thinking_then_rate_limit", []types.StreamResponse{thinking, rate}, nil, false, 1},
		{"tool_then_rate_limit", []types.StreamResponse{tool, rate}, nil, false, 1},
		{"answer_then_incomplete", []types.StreamResponse{answer, incomplete}, nil, false, 1},
		{"answer_then_eof", []types.StreamResponse{answer}, nil, false, 1},
		{"answer_then_auth", []types.StreamResponse{answer, permanent}, nil, false, 0},
		{"answer_then_canceled", []types.StreamResponse{answer, canceled}, nil, false, 0},
		{"answer_then_budget", []types.StreamResponse{answer, budget}, nil, false, 0},
		{"http_auth", nil, &api.HTTPError{StatusCode: 401}, false, 0},
		{"http_rate_limit", nil, &api.HTTPError{StatusCode: 429}, true, 1},
		{"http_budget", nil, &api.HTTPError{StatusCode: 429, Body: `{"error":{"code":"insufficient_quota"}}`}, false, 0},
		{"budget_interception", nil, fmt.Errorf("wrapped: %w", api.ErrBudget), false, 0},
		{"canceled_request", nil, context.Canceled, false, 0},
		{"timeout_request", nil, context.DeadlineExceeded, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			primary := &fallbackStreamChat{frames: tc.frames, err: tc.err}
			secondary := &fallbackStreamChat{frames: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: "fallback", Done: true, FinishReason: "stop"}}}
			clients := []*fallbackStreamChat{primary, secondary}
			index := 0
			next := func() (modelChoice, error) {
				if index == len(clients) {
					return modelChoice{}, nil
				}
				id := fmt.Sprintf("%s-%d", tc.name, index)
				permit, err := ledger.Allow(t.Context(), policy, id, id)
				client := clients[index]
				index++
				return modelChoice{client: client, permit: permit}, err
			}
			stream, err := chatStreamWithFallback(t.Context(), nil, nil, next)
			if tc.err != nil && !tc.fallback {
				require.ErrorIs(t, err, tc.err)
			} else {
				require.NoError(t, err)
			}
			var got []types.StreamResponse
			if stream != nil {
				for frame := range stream {
					got = append(got, frame)
				}
			}
			require.Equal(t, 1, primary.calls)
			if tc.fallback {
				require.Equal(t, 1, secondary.calls)
				require.Equal(t, secondary.frames, got)
			} else {
				require.Zero(t, secondary.calls)
				require.Equal(t, tc.frames, got)
			}
			var state struct{ Failures int }
			require.NoError(t, db.Table("model_circuits").Where("model_id=?", tc.name+"-0").Take(&state).Error)
			require.Equal(t, tc.failures, state.Failures)
		})
	}
}

func TestModelStreamFallbackCancellation(t *testing.T) {
	for _, afterOutput := range []bool{false, true} {
		t.Run(fmt.Sprint(afterOutput), func(t *testing.T) {
			db := recoverySQLite(t)
			ledger := governance.New(db)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			policy, err := ledger.Policy(ctx)
			require.NoError(t, err)
			permit, err := ledger.Allow(ctx, policy, "primary", "primary")
			require.NoError(t, err)
			primary := &fallbackStreamChat{cancel: cancel}
			if afterOutput {
				primary = &fallbackStreamChat{frames: []types.StreamResponse{{ResponseType: types.ResponseTypeAnswer, Content: "partial"}}, waitForCancel: true}
			}
			choices := 0
			stream, err := chatStreamWithFallback(ctx, nil, nil, func() (modelChoice, error) { choices++; return modelChoice{client: primary, permit: permit}, nil })
			if afterOutput {
				require.NoError(t, err)
				require.Equal(t, "partial", (<-stream).Content)
				cancel()
				for range stream {
				}
			} else {
				require.ErrorIs(t, err, context.Canceled)
			}
			require.Equal(t, 1, choices)
			var failures int
			require.NoError(t, db.Table("model_circuits").Select("failures").Where("model_id=?", "primary").Scan(&failures).Error)
			require.Zero(t, failures)
		})
	}
}

func TestModelStreamFallbackHalfOpen(t *testing.T) {
	db := recoverySQLite(t)
	ledger := governance.New(db)
	ctx := t.Context()
	policy, err := ledger.Policy(ctx)
	require.NoError(t, err)
	permit, err := ledger.Allow(ctx, policy, "primary", "primary")
	require.NoError(t, err)
	require.NoError(t, permit.Complete(ctx, true))
	require.NoError(t, db.Exec("UPDATE model_circuits SET blocked_until=? WHERE model_id=?", time.Now().Add(-time.Minute).Unix(), "primary").Error)
	var probes atomic.Int32
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			permit, err := ledger.Allow(ctx, policy, "primary", "primary")
			if err != nil {
				t.Error(err)
				return
			}
			if permit != nil {
				probes.Add(1)
			}
		}()
	}
	wg.Wait()
	require.EqualValues(t, 1, probes.Load())
}

func TestModelStreamFallbackKeepsLastErrorMetadata(t *testing.T) {
	frame := types.StreamResponse{ResponseType: types.ResponseTypeError, ErrorClass: api.StreamErrorRateLimit, Content: "neutral", ErrorCode: "rate_limit_exceeded", ErrorType: "rate_limit_error", ErrorParam: "model", ErrorProviderStatus: 429}
	client := &fallbackStreamChat{frames: []types.StreamResponse{frame}}
	index := 0
	_, err := chatStreamWithFallback(t.Context(), nil, nil, func() (modelChoice, error) {
		index++
		if index == 1 {
			return modelChoice{client: client}, nil
		}
		return modelChoice{}, nil
	})
	var provider *api.StreamErrorDetails
	require.True(t, errors.As(err, &provider))
	require.Equal(t, frame.ErrorCode, provider.Code)
	require.Equal(t, frame.ErrorType, provider.Type)
	require.Equal(t, frame.ErrorParam, provider.Param)
}

type fallbackRepo struct {
	interfaces.ModelRepository
	base string
}

func (r fallbackRepo) GetByID(_ context.Context, id string) (*types.Model, error) {
	m := &types.Model{ID: id, Name: id, Type: types.ModelTypeKnowledgeQA, Status: types.ModelStatusActive, Source: types.ModelSourceRemote, ChannelID: id, Channel: &types.ModelChannel{ID: id, Status: "active"}, Parameters: types.ModelParameters{Provider: "generic", BaseURL: r.base}}
	switch id {
	case "vision":
		m.Type = types.ModelTypeVLLM
		m.Parameters.APIKey = "fixture-vision-credential"
	case "disabled":
		m.Channel.Status = "disabled"
	case "small":
		m.Parameters.ContextWindow = 3000
	}
	return m, nil
}
func TestModelFallbackBillsActualRequests(t *testing.T) {
	t.Setenv("SSRF_WHITELIST", "127.0.0.1")
	utils.ResetSSRFWhitelistForTest()
	t.Cleanup(utils.ResetSSRFWhitelistForTest)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if body.Model != "primary" && body.Model != "secondary" {
			t.Errorf("unexpected fallback %s", body.Model)
		}
		if body.Model == "primary" {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if body.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintln(w, `data: {"choices":[{"index":0,"delta":{"content":"answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
			fmt.Fprint(w, "\ndata: [DONE]\n\n")
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
	}))
	defer srv.Close()
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "governed.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	ctx := context.Background()
	ledger := governance.New(db)
	p, err := ledger.Policy(ctx)
	require.NoError(t, err)
	require.True(t, fixedModel(ctx, []chat.Message{{ReasoningSignature: "bound"}}, nil))
	require.True(t, fixedModel(ctx, nil, &api.Options{RequireImage: true}))
	require.True(t, fixedModel(api.WithScope(ctx, api.ModelScope{Source: "probe"}), nil, nil))
	require.Empty(t, p.Fallbacks["primary"])
	p.Fallbacks["primary"] = []string{"disabled", "small", "secondary"}
	_, err = ledger.Update(ctx, p)
	require.NoError(t, err)
	svc := NewGovernedModelService(nil, fallbackRepo{base: srv.URL}, nil, nil, nil, ledger)
	client, err := svc.GetChatModel(ctx, "primary")
	require.NoError(t, err)
	msg := []chat.Message{{Role: "user", Content: "hi"}}
	res, err := client.Chat(ctx, msg, &api.Options{MaxTokens: 18384})
	require.NoError(t, err)
	require.Equal(t, "secondary", res.EffectiveModelID)
	require.Equal(t, "secondary", res.EffectiveModelName)
	stream, err := client.ChatStream(ctx, msg, &api.Options{MaxTokens: 18384})
	require.NoError(t, err)
	var text string
	for part := range stream {
		text += part.Content
	}
	require.Equal(t, "answer", text)
	_, err = client.Chat(api.WithScope(ctx, api.ModelScope{Source: "debug"}), msg, nil)
	require.Error(t, err)
	report, err := ledger.Report(ctx, "", "", 100)
	require.NoError(t, err)
	require.Len(t, report.Recent, 5)
	require.Len(t, report.Models, 2)
	require.EqualValues(t, 3, report.Models[0].Calls)
	require.EqualValues(t, 2, report.Models[1].Calls)
	require.EqualValues(t, 6, report.Models[1].Tokens)
}

func TestWikiFallbackAfterGatewayTimeout(t *testing.T) {
	t.Setenv("SSRF_WHITELIST", "127.0.0.1")
	utils.ResetSSRFWhitelistForTest()
	t.Cleanup(utils.ResetSSRFWhitelistForTest)
	var primary, secondary atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		switch req.Model {
		case "primary":
			primary.Add(1)
			w.WriteHeader(http.StatusGatewayTimeout)
		case "secondary":
			secondary.Add(1)
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"{}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
		default:
			t.Errorf("unexpected model %q", req.Model)
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	db := recoverySQLite(t)
	ctx := t.Context()
	ledger := governance.New(db)
	p, err := ledger.Policy(ctx)
	require.NoError(t, err)
	p.Fallbacks["primary"] = []string{"secondary"}
	_, err = ledger.Update(ctx, p)
	require.NoError(t, err)
	s, ops := wikiTestClaim(t, db)
	s.modelService = NewGovernedModelService(nil, fallbackRepo{base: srv.URL}, nil, nil, nil, ledger)
	for _, step := range []struct {
		id    string
		calls int32
	}{{"primary", 1}, {"secondary", 1}, {"primary", 2}} {
		run := newWikiRun(s, ops)
		doc := run.docs["doc"]
		require.NoError(t, doc.prepare(ctx, "kb", "zh"))
		model, err := s.wikiModel(ctx, step.id)
		require.NoError(t, err)
		result, err := s.generateWithTemplateResult(run.context(ctx, "", doc), model, types.WikiCandidateSlugPrompt, nil)
		require.NoError(t, err)
		require.Equal(t, "{}", result.Content)
		require.Equal(t, step.calls, primary.Load())
		require.Equal(t, step.calls, secondary.Load())
	}
	report, err := ledger.Report(ctx, "", "", 10)
	require.NoError(t, err)
	require.Len(t, report.Recent, 4)
	require.Len(t, report.Models, 2)
	for _, usage := range report.Models {
		require.EqualValues(t, 2, usage.Calls)
		if usage.ModelID == "secondary" {
			require.EqualValues(t, 6, usage.Tokens)
		}
	}
}

func TestVisionUsesChatTransportOnce(t *testing.T) {
	t.Setenv("SSRF_WHITELIST", "127.0.0.1")
	utils.ResetSSRFWhitelistForTest()
	t.Cleanup(utils.ResetSSRFWhitelistForTest)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture-vision-credential" {
			t.Error("missing test credential")
		}
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":{"message":"fixture-private-error"}}`)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"fixture-private-caption"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`)
	}))
	defer server.Close()
	ctx := t.Context()
	ledger := governance.New(recoverySQLite(t))
	svc := NewGovernedModelService(nil, fallbackRepo{base: server.URL}, nil, nil, nil, ledger)
	client, err := svc.GetVLMModel(ctx, "vision")
	require.NoError(t, err)
	var logs bytes.Buffer
	app := logger.GetLogger(ctx).Logger
	defer app.SetLevel(app.GetLevel())
	defer logger.SetOutput(app.Out)
	logger.SetLogLevel(logger.LevelInfo)
	logger.SetOutput(&logs)
	predict := func() (string, error) {
		return client.Predict(ctx, [][]byte{[]byte("fixture-image")}, "fixture-private-prompt")
	}
	_, err = predict()
	require.Error(t, err)
	caption, err := predict()
	require.NoError(t, err)
	require.Equal(t, "fixture-private-caption", caption)
	require.EqualValues(t, 2, calls.Load())
	report, err := ledger.Report(ctx, "", "", 100)
	require.NoError(t, err)
	require.Len(t, report.Recent, 2)
	for _, row := range report.Recent {
		require.Equal(t, types.ModelTypeVLLM, row.Kind)
		require.Equal(t, "vision", row.ModelID)
	}
	require.EqualValues(t, 7, report.Models[0].Tokens)
	raw, err := json.Marshal(report)
	require.NoError(t, err)
	require.Contains(t, logs.String(), "[LLM Request]")
	for _, marker := range []string{"fixture-private-", "fixture-vision-credential", "Zml4dHVyZS1pbWFnZQ"} {
		require.NotContains(t, logs.String(), marker)
		require.NotContains(t, string(raw), marker)
	}
}
