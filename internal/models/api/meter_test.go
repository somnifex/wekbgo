package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

type meterSpy struct {
	requests []Reservation
	results  []Settlement
	sent     int
}

func (m *meterSpy) Reserve(ctx context.Context, r Reservation) error {
	m.requests = append(m.requests, r)
	return nil
}
func (m *meterSpy) Settle(ctx context.Context, id string, s Settlement) error {
	m.results = append(m.results, s)
	return nil
}
func (m *meterSpy) RoundTrip(r *http.Request) (*http.Response, error) {
	m.sent++
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}}, nil
}
func TestMeterOnlySettlesAfterResponse(t *testing.T) {
	m := &meterSpy{}
	ep := Endpoint{ModelID: "row", Client: &http.Client{Transport: m}, Billing: Billing{Kind: types.ModelTypeKnowledgeQA, Meter: m}}
	req, _ := http.NewRequest("POST", "https://test.example.org", strings.NewReader(`{"max_completion_tokens":172}`))
	resp, err := ep.Do(req)
	require.NoError(t, err)
	require.Empty(t, m.results)
	require.EqualValues(t, 172, m.requests[0].Output)
	FinishResponse(resp.Body, &types.TokenUsage{TotalTokens: 20}, "stop", 0)
	resp.Body.Close()
	require.Len(t, m.results, 1)
	require.Equal(t, Settled, m.results[0].Status)
	req2, _ := http.NewRequest("POST", "https://test.example.org", strings.NewReader("{}"))
	resp, err = ep.Do(req2)
	require.NoError(t, err)
	resp.Body.Close()
	require.NotEqual(t, m.requests[0].ID, m.requests[1].ID)
	require.Equal(t, Unknown, m.results[1].Status)
	_, err = ep.Do(req2.WithContext(WithSendCheck(req.Context(), func() error { return ErrBudget })))
	require.ErrorIs(t, err, ErrBudget)
	require.Equal(t, 2, m.sent)
	require.Equal(t, Cancelled, m.results[2].Status)
}
func TestModelWireOutputLimit(t *testing.T) {
	for _, raw := range []string{`{"max_tokens":16}`, `{"max_output_tokens":16}`, `{"generationConfig":{"maxOutputTokens":16}}`} {
		require.Equal(t, 16, WireOutputLimit([]byte(raw), 1000))
	}
	require.Equal(t, 1000, WireOutputLimit(nil, 1000))
	require.Equal(t, 4096, WireOutputLimit(nil, 0))
}

func TestReportedZeroSettlement(t *testing.T) {
	for _, tc := range []struct {
		usage    types.TokenUsage
		reported bool
	}{
		{NewTokenUsage(nil, nil, nil), false},
		{NewTokenUsage(new(0), nil, nil), false},
		{NewTokenUsage(new(0), new(0), nil), true},
		{NewTokenUsage(nil, nil, new(0)), true},
	} {
		m := &meterSpy{}
		b := &meteredBody{ctx: t.Context(), meter: m, request: Reservation{Input: 12, Output: 50}}
		FinishResponse(b, &tc.usage, "stop", 0)
		require.Len(t, m.results, 1)
		if tc.reported {
			require.Equal(t, Settled, m.results[0].Status)
			require.Zero(t, m.results[0].Usage.TotalTokens)
		} else {
			require.Equal(t, Estimated, m.results[0].Status)
			require.Equal(t, 62, m.results[0].Usage.TotalTokens)
		}
	}
}

func TestZeroUsageOnInterruptedAndInputOnlyRequests(t *testing.T) {
	m := &meterSpy{}
	body := func() *meteredBody {
		return &meteredBody{ctx: t.Context(), meter: m, request: Reservation{Kind: types.ModelTypeEmbedding, Input: 20}}
	}
	zero := NewTokenUsage(nil, nil, new(0))
	FinishResponse(body(), &zero, "network_error", 0)
	require.Equal(t, Unknown, m.results[0].Status)
	for _, data := range []string{`{"usage":{"input_tokens":0}}`, `{"usageMetadata":{"totalTokenCount":0}}`, `{"usage":{"prompt_tokens":0}}`} {
		finishJSON(body(), []byte(data))
		require.Equal(t, Settled, m.results[len(m.results)-1].Status)
		require.Zero(t, m.results[len(m.results)-1].Usage.TotalTokens)
	}
	finishJSON(body(), []byte(`{"usage":{}}`))
	require.Equal(t, Estimated, m.results[len(m.results)-1].Status)
}
