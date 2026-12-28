package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/models/api/anthropicmessages"
	"github.com/somnifex/wekbgo/internal/models/api/googlegenai"
	"github.com/somnifex/wekbgo/internal/models/api/openaicompletions"
	"github.com/somnifex/wekbgo/internal/models/api/openairesponses"
	"github.com/somnifex/wekbgo/internal/utils"
	"github.com/stretchr/testify/require"
)

func TestZeroUsageOnWire(t *testing.T) {
	t.Setenv("SSRF_WHITELIST", "127.0.0.1")
	utils.ResetSSRFWhitelistForTest()
	t.Cleanup(utils.ResetSSRFWhitelistForTest)
	for _, tc := range []struct {
		name, body, field, counts string
	}{
		{"completions", `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`, "usage", `{"total_tokens":0}`},
		{"responses", `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}]}`, "usage", `{"input_tokens":0,"output_tokens":0}`},
		{"anthropic", `{"type":"message","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn"}`, "usage", `{"input_tokens":0,"output_tokens":0}`},
		{"google", `{"candidates":[{"content":{"parts":[{"text":"ok"}]},"finishReason":"STOP"}]}`, "usageMetadata", `{"totalTokenCount":0}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, counts := range []string{"", "null", "{}", tc.counts} {
				var body map[string]json.RawMessage
				require.NoError(t, json.Unmarshal([]byte(tc.body), &body))
				if counts != "" {
					body[tc.field] = json.RawMessage(counts)
				}
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(body)
				}))
				defer server.Close()
				ep := api.Endpoint{BaseURL: server.URL, Model: "test", Auth: api.NoAuth(), Client: server.Client()}
				chat := openaicompletions.New(openaicompletions.Config{Endpoint: ep, Settings: api.DefaultOpenAICompletions()}).Chat
				switch tc.name {
				case "responses":
					chat = openairesponses.New(openairesponses.Config{Endpoint: ep, Settings: api.DefaultOpenAIResponses()}).Chat
				case "anthropic":
					chat = anthropicmessages.New(anthropicmessages.Config{Endpoint: ep, Settings: api.DefaultAnthropicMessages()}).Chat
				case "google":
					chat = googlegenai.New(googlegenai.Config{Endpoint: ep, Settings: api.DefaultGoogleGenerativeAI()}).Chat
				}
				result, err := chat(t.Context(), []api.Message{{Role: "user", Content: "Hello"}}, &api.Options{MaxTokens: 16})
				require.NoError(t, err)
				require.Equal(t, "ok", result.Content)
				require.Equal(t, counts == tc.counts, result.Usage.Reported)
				require.Zero(t, result.Usage.TotalTokens)
			}
		})
	}
}
