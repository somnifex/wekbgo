package service

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/models/chat"
	"github.com/somnifex/wekbgo/internal/models/governance"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type isolatedWikiModel struct {
	promptRecorder
	calls atomic.Int32
	gate  chan struct{}
}

func (m *isolatedWikiModel) Chat(ctx context.Context, _ []chat.Message, _ *chat.ChatOptions) (*types.ChatResponse, error) {
	m.calls.Add(1)
	select {
	case <-m.gate:
		return &types.ChatResponse{Content: "{}", FinishReason: "stop"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestWikiSingleflightScopeIsolation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &wikiIngestService{}
		m := &isolatedWikiModel{gate: make(chan struct{})}
		base := api.ModelScope{Source: "wiki", KB: "a", Document: "doc", Task: "task"}
		contexts := []context.Context{api.WithScope(t.Context(), base), api.WithScope(t.Context(), base)}
		for _, scope := range []api.ModelScope{
			{Source: "wiki", KB: "b", Document: "doc", Task: "task"},
			{Source: "wiki", KB: "a", Document: "other", Task: "task"},
			{Source: "wiki", KB: "a", Document: "doc", Task: "other"},
		} {
			contexts = append(contexts, api.WithScope(t.Context(), scope))
		}
		results := make(chan error, len(contexts))
		for _, ctx := range contexts {
			go func() {
				_, err := s.generateWithTemplateResult(ctx, m, types.WikiCandidateSlugPrompt, nil)
				results <- err
			}()
		}
		synctest.Wait()
		require.EqualValues(t, 4, m.calls.Load())
		close(m.gate)
		for range contexts {
			require.NoError(t, <-results)
		}
	})
}

func TestWikiRequestScopeIncludesPendingRevision(t *testing.T) {
	work := &wikiWork{op: WikiPendingOp{KnowledgeID: "doc", dbID: 1}, plan: types.WikiIngestPlan{KnowledgeBaseID: "kb", SourceAttempt: 2, SourceRevision: "rev"}}
	run := &wikiRun{}
	key := func() string { return wikiRequestScopeKey(run.context(t.Context(), "slug", work)) }
	initial := key()
	work.op.dbID++
	require.NotEqual(t, initial, key())
	work.op.dbID--
	work.plan.SourceAttempt++
	require.NotEqual(t, initial, key())
	work.plan.SourceAttempt--
	work.plan.SourceRevision = "next"
	require.NotEqual(t, initial, key())
	work.plan.SourceRevision = "rev"
	require.Equal(t, initial, key())
}

type wikiPolicyModelService struct {
	interfaces.ModelService
	ledger *governance.Service
}

func (s wikiPolicyModelService) Governance() *governance.Service { return s.ledger }

func TestWikiMapStepPolicyRevisionIsolation(t *testing.T) {
	db := recoverySQLite(t)
	s, ops := wikiTestClaim(t, db)
	ledger := governance.New(db)
	s.modelService = wikiPolicyModelService{ledger: ledger}
	w := newWikiRun(s, ops).docs["doc"]
	require.NoError(t, w.prepare(t.Context(), "kb", "zh"))
	ctx := (&wikiRun{store: w.store}).context(t.Context(), "", w)
	m := &promptRecorder{id: "a"}
	call := func() {
		t.Helper()
		_, err := s.generateWithTemplateResult(ctx, m, types.WikiCandidateSlugPrompt, nil)
		require.NoError(t, err)
	}
	call()
	call()
	require.Len(t, m.formats, 1)
	policy, err := ledger.Policy(ctx)
	require.NoError(t, err)
	_, err = ledger.Update(ctx, policy)
	require.NoError(t, err)
	call()
	require.Len(t, m.formats, 2)
}

func TestWikiRelaxedMapStepDoesNotImpersonateJSON(t *testing.T) {
	db := recoverySQLite(t)
	s, ops := wikiTestClaim(t, db)
	run := newWikiRun(s, ops)
	w := run.docs["doc"]
	require.NoError(t, w.prepare(t.Context(), "kb", "zh"))
	ctx := run.context(t.Context(), "", w)
	m := &wikiScriptedModel{failures: []error{&api.HTTPError{StatusCode: 400, Body: "response_format is unsupported"}}}
	result, err := s.generateWithTemplateResult(ctx, m, types.WikiCandidateSlugPrompt, nil)
	require.NoError(t, err)
	require.True(t, result.Relaxed)
	require.Len(t, m.formats, 2)
	var steps []types.WikiIngestMapStep
	require.NoError(t, db.Find(&steps).Error)
	require.Len(t, steps, 1)
	var saved wikiTemplateResult
	require.NoError(t, json.Unmarshal([]byte(steps[0].Payload), &saved))
	require.True(t, saved.Relaxed)
	strict, err := s.generateWithTemplateResult(ctx, m, types.WikiCandidateSlugPrompt, nil)
	require.NoError(t, err)
	require.False(t, strict.Relaxed)
	require.NotEqual(t, saved.RequestDigest, strict.RequestDigest)
	require.Len(t, m.formats, 3)
	require.JSONEq(t, `{"type":"json_object"}`, m.formats[2])
	_, err = s.generateWithTemplateResult(ctx, m, types.WikiCandidateSlugPrompt, nil)
	require.NoError(t, err)
	require.Len(t, m.formats, 3)
}
