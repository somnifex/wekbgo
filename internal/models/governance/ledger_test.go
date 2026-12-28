package governance

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/models/api/openaitranscriptions"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func testLedger(t *testing.T) *Service {
	t.Helper()
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "ledger.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = closeDB() })
	return New(db)
}
func TestWikiUsageAttribution(t *testing.T) {
	s := testLedger(t)
	for i, entry := range []struct{ id, user string }{
		{"first", "alice"}, {"second", "bob"}, {"shared", "alice"}, {"legacy", ""},
	} {
		id := entry.id
		ctx := t.Context()
		scope := api.ModelScope{Source: "wiki", KB: "kb", Task: "batch", Document: id}
		if entry.user != "" {
			ctx = types.TaskInitiator{UserID: entry.user, APIKeyID: uint64(i + 1)}.Apply(ctx)
		}
		if id == "shared" {
			scope.Documents = []string{"first", "second"}
		}
		ctx = api.WithScope(ctx, scope)
		require.NoError(t, s.Reserve(ctx, api.Reservation{ID: id, ModelID: "chat", Input: 2}))
		require.NoError(t, s.Settle(ctx, id, api.Settlement{Status: api.Settled, Usage: types.TokenUsage{PromptTokens: 2}}))
	}
	var rows []Attempt
	require.NoError(t, s.db.Table("model_attempts").Find(&rows).Error)
	require.Len(t, rows, 4)
	byID := map[string]Attempt{}
	for _, a := range rows {
		byID[a.ID] = a
		require.Equal(t, "batch", a.TaskID)
		require.Equal(t, "kb", a.KnowledgeBaseID)
	}
	require.NotEmpty(t, byID["first"].Actor)
	require.NotEmpty(t, byID["second"].Actor)
	require.NotEqual(t, byID["first"].Actor, byID["second"].Actor)
	shared := byID["shared"]
	require.Equal(t, "wiki_batch", shared.Actor)
	require.Zero(t, shared.KeyID)
	require.Empty(t, shared.KnowledgeID)
	require.JSONEq(t, `["first","second"]`, shared.Documents)
	require.Empty(t, byID["legacy"].Actor)
	require.Zero(t, byID["legacy"].KeyID)
}

func TestModelBudgetConcurrency(t *testing.T) {
	s := testLedger(t)
	ctx := context.Background()
	p, err := s.Policy(ctx)
	require.NoError(t, err)
	p.DailyCalls = 1
	p.Fallbacks = map[string][]string{"a": {"a", "b", "b", "c"}}
	saved, err := s.Update(ctx, p)
	require.NoError(t, err)
	require.Equal(t, []string{"b", "c"}, saved.Fallbacks["a"])
	_, err = s.Update(ctx, p)
	require.ErrorIs(t, err, ErrRevision)
	results := make(chan error, 2)
	for _, id := range []string{"one", "two"} {
		go func() { results <- s.Reserve(ctx, api.Reservation{ID: id, ModelID: "a", Input: 12}) }()
	}
	a, b := <-results, <-results
	require.True(t, a == nil && errors.Is(b, api.ErrBudget) || b == nil && errors.Is(a, api.ErrBudget), "first=%v second=%v", a, b)
	report, err := s.Report(ctx, "", "", 100)
	require.NoError(t, err)
	require.Len(t, report.Recent, 1)
	require.EqualValues(t, 1, report.Totals[0].Calls)
	require.NoError(t, s.Settle(ctx, report.Recent[0].ID, api.Settlement{Status: api.Cancelled}))
	require.NoError(t, s.Reserve(ctx, api.Reservation{ID: "later", ModelID: "a"}))
}
func TestModelBudgetAccounting(t *testing.T) {
	s := testLedger(t)
	ctx := api.WithScope(types.WithAuditAPIKey(context.Background(), types.AuditAPIKey{ID: 123}), api.ModelScope{Source: "summary", KB: "kb", Document: "doc"})
	now := time.Date(2026, 3, 1, 0, 1, 0, 0, time.FixedZone("test", 3600))
	s.now = func() time.Time { return now }
	p, err := s.Policy(ctx)
	require.NoError(t, err)
	p.DailyCost["USD"] = 0.000020
	_, err = s.Update(ctx, p)
	require.NoError(t, err)
	r := api.Reservation{ID: "a", ModelID: "m", Input: 10, Output: 5}
	require.ErrorIs(t, s.Reserve(ctx, r), api.ErrBudget)
	r.Price = &api.Price{Input: 1, Output: 2}
	require.NoError(t, s.Reserve(ctx, r))
	r.ID = "b"
	require.ErrorIs(t, s.Reserve(ctx, r), api.ErrBudget)
	r.Price.Currency = "CNY"
	require.NoError(t, s.Reserve(ctx, r))
	require.NoError(t, s.Settle(ctx, "a", api.Settlement{Status: api.Unknown}))
	report, err := s.Report(ctx, "2026-02-28", "2026-02-28", 100)
	require.NoError(t, err)
	require.Len(t, report.Totals, 2)
	require.EqualValues(t, 1, report.Totals[1].UnknownCalls)
	require.EqualValues(t, 15, report.Totals[1].ReservedTokens)
	now = now.Add(2 * time.Hour)
	for range 2 {
		require.NoError(t, s.Settle(ctx, "a", api.Settlement{Status: api.Settled, Usage: types.TokenUsage{PromptTokens: 6, CompletionTokens: 1}}))
	}
	report, err = s.Report(ctx, "2026-02-28", "2026-02-28", 100)
	require.NoError(t, err)
	require.Len(t, report.Totals, 2)
	require.Equal(t, 0.000008, report.Totals[1].Cost)
	require.EqualValues(t, 7, report.Totals[1].Tokens)
	require.Zero(t, report.Totals[1].ReservedTokens)
	require.Zero(t, report.Totals[1].UnknownCalls)
	require.Equal(t, "doc", report.Recent[0].KnowledgeID)
	require.EqualValues(t, 123, report.Recent[0].KeyID)
	_, err = s.Report(ctx, "2025-12-01", "2026-03-31", 100)
	require.ErrorIs(t, err, ErrInvalid)
}
func TestModelCircuit(t *testing.T) {
	s := testLedger(t)
	ctx := context.Background()
	p, err := s.Policy(ctx)
	require.NoError(t, err)
	p.FailureThreshold = 1
	p, err = s.Update(ctx, p)
	require.NoError(t, err)
	now := time.Now()
	s.now = func() time.Time { return now }
	permit, err := s.Allow(ctx, p, "a", "first")
	require.NoError(t, err)
	require.NotNil(t, permit)
	require.NoError(t, permit.Complete(ctx, true))
	permit, err = s.Allow(ctx, p, "a", "first")
	require.NoError(t, err)
	require.Nil(t, permit)
	permit, err = s.Allow(ctx, p, "a", "second")
	require.NoError(t, err)
	require.NotNil(t, permit)
	now = now.Add(61 * time.Second)
	probe, err := s.Allow(ctx, p, "a", "first")
	require.NoError(t, err)
	require.NotNil(t, probe)
	other, err := s.Allow(ctx, p, "a", "first")
	require.NoError(t, err)
	require.Nil(t, other)
	require.NoError(t, probe.Complete(ctx, false))
	other, err = s.Allow(ctx, p, "a", "first")
	require.NoError(t, err)
	require.NotNil(t, other)
}

func TestTranscriptionSecondsAndFreePrice(t *testing.T) {
	t.Setenv("SSRF_WHITELIST", "127.0.0.1")
	s := testLedger(t)
	ctx := context.Background()
	p, err := s.Policy(ctx)
	require.NoError(t, err)
	p.DailyCost["USD"] = 1
	_, err = s.Update(ctx, p)
	require.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("model") == "duration" {
			_, _ = w.Write([]byte(`{"text":"ok","duration":1.25}`))
		} else {
			_, _ = w.Write([]byte(`{"text":"ok","usage":{"seconds":2.5}}`))
		}
	}))
	defer server.Close()
	for _, name := range []string{"duration", "usage"} {
		client := openaitranscriptions.New(openaitranscriptions.Config{Endpoint: api.Endpoint{
			URL: server.URL, Client: server.Client(), Model: name, ModelID: name,
			Billing: api.Billing{Kind: types.ModelTypeASR, Meter: s, Price: &api.Price{Currency: "USD"}},
		}})
		_, err := client.Transcribe(ctx, api.TranscriptionRequest{FileName: "sample.wav", Audio: []byte("RIFF")})
		require.NoError(t, err)
	}
	report, err := s.Report(ctx, "", "", 10)
	require.NoError(t, err)
	require.Len(t, report.Totals, 1)
	total := report.Totals[0]
	require.Equal(t, "USD", total.Currency)
	require.EqualValues(t, 2, total.Calls)
	require.Equal(t, 3.75, total.AudioSeconds)
	require.Zero(t, total.Tokens)
	require.Zero(t, total.Cost)
	require.Zero(t, total.ReservedTokens)
	require.Zero(t, total.EstimatedCalls)
}
