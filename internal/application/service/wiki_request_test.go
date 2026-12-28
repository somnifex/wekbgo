package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/config"
	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/models/chat"
	"github.com/somnifex/wekbgo/internal/models/vlm"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type promptRecorder struct {
	recoveryChat
	id, actual string
	formats    []string
}

func (m *promptRecorder) GetModelID() string   { return m.id }
func (m *promptRecorder) GetModelName() string { return m.id }
func (m *promptRecorder) WikiModelKey() string { return "key" }
func (m *promptRecorder) Chat(_ context.Context, _ []chat.Message, opts *chat.ChatOptions) (*types.ChatResponse, error) {
	m.formats = append(m.formats, string(opts.Format))
	return &types.ChatResponse{Content: `{"summary":"文档记录了月球引力对潮汐的影响。"}`, FinishReason: "stop", EffectiveModelID: m.actual, EffectiveModelName: m.actual, EffectiveModelKey: "key"}, nil
}

func TestSummaryAndWikiRequestFormats(t *testing.T) {
	m := &promptRecorder{id: "a"}
	conv := &config.ConversationConfig{GenerateSummaryPrompt: "摘要"}
	s := knowledgeService{config: &config.Config{Conversation: conv}, chunkRepo: repository.NewChunkRepository(recoverySQLite(t))}
	for _, format := range []string{"json", ""} {
		conv.GenerateSummaryOutputFormat = format
		_, err := s.getSummary(t.Context(), m, &types.Knowledge{ID: "doc"}, []*types.Chunk{{ID: "old", IsEnabled: true, ContentRevision: 1, Content: strings.Repeat("潮汐变化与月球引力有关。", 30)}})
		require.NoError(t, err)
	}
	require.Contains(t, m.formats[0], "summary")
	require.Empty(t, m.formats[1])
	wiki := &wikiIngestService{}
	for i, prompt := range []string{types.WikiKnowledgeExtractPrompt, types.WikiCandidateSlugPrompt, types.WikiChunkCitationPrompt, types.WikiDeduplicationPrompt, types.WikiTaxonomyPlanPrompt, types.WikiPageModifyUserPrompt, types.WikiSummaryPrompt} {
		_, err := wiki.generateWithTemplateResult(t.Context(), m, prompt, nil)
		require.NoError(t, err)
		if i < 5 {
			require.JSONEq(t, `{"type":"json_object"}`, m.formats[i+2])
		} else {
			require.Empty(t, m.formats[i+2])
		}
	}
}

func wikiTestClaim(t *testing.T, db *gorm.DB) (*wikiIngestService, []WikiPendingOp) {
	t.Helper()
	ctx := t.Context()
	pending := repository.NewTaskPendingOpsRepository(db)
	require.NoError(t, pending.Enqueue(ctx, &types.TaskPendingOp{TaskType: wikiTaskType, Scope: wikiTaskScope, ScopeID: "kb", DedupKey: "doc", Op: WikiOpIngest, Payload: []byte(`{"op":"ingest","knowledge_id":"doc"}`)}))
	rows, err := pending.ClaimBatch(ctx, wikiTaskType, wikiTaskScope, "kb", 1, time.Now().Add(-time.Minute))
	require.NoError(t, err)
	require.Len(t, rows, 1)
	s := &wikiIngestService{pendingRepo: pending}
	ops, _ := s.decodePendingRows(ctx, rows)
	return s, ops
}

func TestWikiMapStepReuse(t *testing.T) {
	db := recoverySQLite(t)
	ctx := t.Context()
	s, ops := wikiTestClaim(t, db)
	restart := func() context.Context {
		t.Helper()
		run := newWikiRun(s, ops)
		w := run.docs["doc"]
		require.NoError(t, w.prepare(ctx, "kb", "zh"))
		return run.context(ctx, "", w)
	}
	m := &promptRecorder{id: "a", actual: "b"}
	call := func(c context.Context) {
		t.Helper()
		res, err := s.generateWithTemplateResult(c, m, types.WikiCandidateSlugPrompt, nil)
		require.NoError(t, err)
		require.Equal(t, "b/b/key", res.ActualKey)
	}
	first := restart()
	call(first)
	call(first)
	require.Len(t, m.formats, 2)
	m.id = "b"
	second := restart()
	call(second)
	require.Len(t, m.formats, 2)
	call(context.WithValue(second, wikiSegmentKey{}, 1))
	require.Len(t, m.formats, 3)
	q := wikiReq(second)
	res := wikiTemplateResult{Content: `{"ok":true}`, FinishReason: "stop"}
	_, err := q.mapStep(second, "b", "wiki_knowledge_extract", "json", "image1", &res, true)
	require.NoError(t, err)
	for _, tc := range [][2]string{{"json", "image1"}, {"text", "image1"}, {"json", "image2"}} {
		hit, err := q.mapStep(second, "b", "wiki_knowledge_extract", tc[0], tc[1], &wikiTemplateResult{}, false)
		require.NoError(t, err)
		require.Equal(t, tc[0] == "json" && tc[1] == "image1", hit)
	}
	for _, change := range []string{
		"UPDATE knowledges SET enable_status='disabled' WHERE id='doc'",
		"UPDATE knowledges SET knowledge_base_id='elsewhere' WHERE id='doc'",
		"UPDATE knowledges SET version_stage=true WHERE id='doc'",
	} {
		require.NoError(t, db.Exec(change).Error)
		_, err = q.mapStep(second, "b", "wiki_knowledge_extract", "json", "image2", &res, true)
		require.Error(t, err)
		require.NoError(t, db.Exec("UPDATE knowledges SET knowledge_base_id='kb',enable_status='enabled',version_stage=false WHERE id='doc'").Error)
	}
	require.NoError(t, db.Exec("UPDATE chunks SET id='replacement' WHERE id='old'").Error)
	_, err = q.mapStep(second, "b", "wiki_knowledge_extract", "json", "image2", &res, true)
	require.ErrorIs(t, err, errWikiPageSourceChanged)
	require.NoError(t, db.Exec("UPDATE chunks SET id='old' WHERE id='replacement'").Error)
	require.NoError(t, db.Exec("UPDATE chunks SET content='新正文', content_revision=content_revision+1 WHERE id='old'").Error)
	_, err = q.mapStep(second, "b", "wiki_knowledge_extract", "json", "image2", &res, true)
	require.ErrorIs(t, err, errWikiPageSourceChanged)
}

func TestWikiBatchLimits(t *testing.T) {
	t.Setenv("WEKBGO_WIKI_HUB_MAX_BYTES", "65536")
	t.Setenv("WEKBGO_WIKI_HUB_MAX_SOURCES", "32")
	page := &types.WikiPage{Content: strings.Repeat("a", 65535)}
	for i := range 31 {
		page.SourceRefs = append(page.SourceRefs, fmt.Sprint(i))
	}
	page.SourceRefs = append(page.SourceRefs, "1")
	require.False(t, wikiUseContributions(page))
	page.Content += "a"
	require.True(t, wikiUseContributions(page))
	page.Content = ""
	page.SourceRefs = append(page.SourceRefs, "31")
	require.True(t, wikiUseContributions(page))
	ctx := t.Context()
	run := &wikiRun{}
	q := &wikiRequest{run: run}
	require.NoError(t, q.called(ctx, nil, errors.New("403 rate limit")))
	require.NoError(t, q.before(ctx, "wiki_summary", nil))
	require.NoError(t, q.called(ctx, nil, errors.New("401 unauthorized")))
	for range 2 {
		require.ErrorIs(t, q.before(ctx, "wiki_summary", nil), errWikiProviderAuth)
	}
	next := &wikiRequest{run: &wikiRun{}}
	require.NoError(t, next.before(ctx, "wiki_summary", nil))
	t.Setenv("WEKBGO_WIKI_REWRITE_MAX_INPUT_BYTES", "6")
	require.NoError(t, next.before(ctx, "wiki_page_modify", []chat.Message{{Content: "潮汐"}}))
	require.ErrorIs(t, next.before(ctx, "wiki_page_modify", []chat.Message{{Content: "潮汐"}, {Content: "!"}}), errRewriteBudget)
}

func TestWikiBatchAuthDuringBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := &wikiIngestService{}
		ctx := (&wikiRun{}).context(t.Context(), "")
		generate := func(ctx context.Context, model *wikiScriptedModel) error {
			_, err := svc.generateWithTemplateResult(ctx, model, types.WikiCandidateSlugPrompt, nil)
			return err
		}
		limited := &api.HTTPError{StatusCode: 403, Body: "调用频率（QPM）超限"}
		start := time.Now()
		model := &wikiScriptedModel{failures: []error{limited, limited}}
		require.NoError(t, generate(ctx, model))
		require.Len(t, model.formats, 3)
		require.Equal(t, 3*wikiLLMBackoffBase, time.Since(start))

		results := make(chan error, 2)
		var waiting []*wikiScriptedModel
		for _, id := range []string{"a", "b"} {
			m := &wikiScriptedModel{promptRecorder: promptRecorder{id: id}, failures: []error{limited}}
			waiting = append(waiting, m)
			go func() { results <- generate(ctx, m) }()
		}
		synctest.Wait()
		denied := &wikiScriptedModel{failures: []error{&api.HTTPError{StatusCode: 403, Body: "forbidden"}}}
		require.ErrorIs(t, generate(ctx, denied), errWikiProviderAuth)
		for _, m := range waiting {
			require.ErrorIs(t, <-results, errWikiProviderAuth)
			require.Len(t, m.formats, 1)
		}
		require.NoError(t, generate((&wikiRun{}).context(t.Context(), ""), denied))
	})
}

func TestWikiEnabledEvidence(t *testing.T) {
	chunks := []*types.Chunk{
		{ID: "hidden", Content: "# 已停用"},
		{ID: "ocr", ParentChunkID: "hidden", ChunkType: types.ChunkTypeImageOCR, Content: "停用图片识别", IsEnabled: true},
		{ID: "caption", ParentChunkID: "hidden", ChunkType: types.ChunkTypeImageCaption, Content: "停用图片说明", IsEnabled: true},
		{ID: "visible", Content: "# 可见标题", IsEnabled: true, ContentRevision: 1},
		{ID: "orphan", ChunkType: types.ChunkTypeImageOCR, Content: "无父段扫描正文", IsEnabled: true},
	}
	require.Equal(t, []*types.Chunk{chunks[3]}, wikiTextSources(chunks))
	content := appendScannedPageText(reconstructContent(chunks), chunks)
	require.NotContains(t, content, "停用")
	require.Contains(t, content, "可见标题")
	require.Contains(t, content, "无父段扫描正文")
	citations := wikiCitationChunks(chunks)
	require.Len(t, citations, 2)
	require.Equal(t, "orphan", citations[1].ID)
	require.Equal(t, types.ChunkTypeText, citations[1].ChunkType)
	require.Equal(t, types.ChunkTypeImageOCR, chunks[4].ChunkType)
}

type wikiEvidenceModel struct {
	promptRecorder
	mu           sync.Mutex
	inputs       strings.Builder
	summaryErr   error
	summaryCalls int
}

func (m *wikiEvidenceModel) Chat(_ context.Context, msgs []chat.Message, opts *chat.ChatOptions) (*types.ChatResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, msg := range msgs {
		m.inputs.WriteString(msg.Content)
	}
	answer := "SUMMARY: 海湾\n\n观测记录"
	if opts != nil && len(opts.Format) > 0 {
		answer = `{"entities":[],"concepts":[],"citations":{},"new_slugs":[]}`
	} else {
		m.summaryCalls++
		if m.summaryErr != nil {
			return nil, m.summaryErr
		}
	}
	return &types.ChatResponse{Content: answer, FinishReason: "stop"}, nil
}

func wikiLogContext(t *testing.T) (context.Context, *bytes.Buffer) {
	var logs bytes.Buffer
	log := logrus.New()
	log.SetOutput(&logs)
	return context.WithValue(t.Context(), types.LoggerContextKey, logrus.NewEntry(log)), &logs
}

func TestWikiSummaryFailureLogs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		db := recoverySQLite(t)
		require.NoError(t, db.Exec("UPDATE chunks SET content=? WHERE id='old'", strings.Repeat("Tidal observations. ", 20)).Error)
		svc, ops := wikiTestClaim(t, db)
		svc.chunkRepo = repository.NewChunkRepository(db)
		svc.knowledgeSvc = &knowledgeService{repo: repository.NewKnowledgeRepository(db)}
		svc.wikiService = NewWikiPageService(repository.NewWikiPageRepository(db), nil, nil, svc.pendingRepo, nil)

		for _, tc := range []struct {
			status int
			code   string
			calls  int
		}{
			{400, "invalid_request", 1},
			{429, "rate_limit", 3},
			{500, "server_error", 3},
		} {
			ctx, logs := wikiLogContext(t)
			body := fmt.Sprintf(`{"error":{"code":%q,"message":"private-summary https://private-host.invalid/?key=private-key"}}`, tc.code)
			provider := &api.HTTPError{StatusCode: tc.status, Body: body}
			model := &wikiEvidenceModel{summaryErr: provider}
			result, updates, err := svc.mapOneDocument(ctx, model, WikiIngestPayload{KnowledgeBaseID: "kb"}, ops[0], svc.newWikiBatchContext("kb", nil))
			require.ErrorIs(t, err, provider)
			require.Equal(t, body, provider.Body)
			require.Equal(t, tc.status == 429, isLikelyRateLimitError(err))
			require.Equal(t, tc.calls, model.summaryCalls)
			require.Nil(t, result)
			require.Empty(t, updates)
			require.NotContains(t, logs.String(), "private-")
			require.Contains(t, logs.String(), fmt.Sprintf("generate summary failed for doc, will requeue: http_status=%d code=%s body_bytes=%d", tc.status, tc.code, len(body)))
		}
	})
}

func TestWikiImageSourceSelection(t *testing.T) {
	ctx := t.Context()
	ocr := "OCR"
	if endpoint := os.Getenv("WEKBGO_TEST_VISION_URL"); endpoint != "" {
		client, err := vlm.NewRemoteAPIVLM(&vlm.Config{
			BaseURL: endpoint, ModelName: os.Getenv("WEKBGO_TEST_VISION_MODEL"),
			APIKey: os.Getenv("WEKBGO_TEST_VISION_KEY"), Provider: "generic",
			InterfaceType: "openai", Source: types.ModelSourceRemote,
		})
		require.NoError(t, err)
		image, err := os.ReadFile("../../../docreader/testdata/images/test_text.png")
		require.NoError(t, err)
		ocr, err = client.Predict(ctx, [][]byte{image}, "只输出图中清晰可见的三个大写英文字母。")
		if err != nil {
			var remote *api.HTTPError
			if errors.As(err, &remote) {
				t.Fatalf("image recognition failed (HTTP %d)", remote.StatusCode)
			}
			t.Fatalf("image recognition failed (%T)", errors.Unwrap(err))
		}
		require.Contains(t, ocr, "OCR")
	}
	db := recoverySQLite(t)
	require.NoError(t, db.Exec("UPDATE knowledges SET title='' WHERE id='doc'").Error)
	require.NoError(t, db.Exec("UPDATE chunks SET content='# 停用标题',is_enabled=false WHERE id='old'").Error)
	const imageURL = "https://example.invalid/scan.png"
	hiddenInfo, err := json.Marshal([]types.ImageInfo{{URL: imageURL, Caption: "停用图片说明", OCRText: "停用识别"}})
	require.NoError(t, err)
	visibleInfo, err := json.Marshal([]types.ImageInfo{{URL: imageURL, OCRText: "有效识别" + ocr}})
	require.NoError(t, err)
	chunks := []types.Chunk{
		{ID: "hidden-ocr", ParentChunkID: "old", ChunkType: types.ChunkTypeImageOCR, Content: "停用识别", ImageInfo: string(hiddenInfo)},
		{ID: "hidden-caption", ParentChunkID: "old", ChunkType: types.ChunkTypeImageCaption, Content: "停用图片说明", ImageInfo: string(hiddenInfo)},
		{ID: "visible", ChunkType: types.ChunkTypeText, Content: "# 有效标题\n![记录](" + imageURL + ")\n" + strings.Repeat("海湾潮汐每小时记录一次。", 14), ContentRevision: 1},
		{ID: "visible-ocr", ParentChunkID: "visible", ChunkType: types.ChunkTypeImageOCR, Content: "有效识别" + ocr, ImageInfo: string(visibleInfo)},
		{ID: "orphan", ChunkType: types.ChunkTypeImageOCR, Content: "无父段扫描正文"},
	}
	for i := range chunks {
		item := &chunks[i]
		item.KnowledgeBaseID, item.KnowledgeID, item.IsEnabled = "kb", "doc", true
		item.SeqID = int64(i + 2)
		item.ChunkIndex = i + 1
		require.NoError(t, db.Create(item).Error)
	}
	svc, ops := wikiTestClaim(t, db)
	svc.chunkRepo = repository.NewChunkRepository(db)
	svc.knowledgeSvc = &knowledgeService{repo: repository.NewKnowledgeRepository(db)}
	svc.wikiService = NewWikiPageService(repository.NewWikiPageRepository(db), nil, nil, svc.pendingRepo, nil)
	model := &wikiEvidenceModel{}
	result, updates, err := svc.mapOneDocument(ctx, model, WikiIngestPayload{KnowledgeBaseID: "kb"}, ops[0], svc.newWikiBatchContext("kb", nil))
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, "有效标题", result.DocTitle)
	require.Len(t, updates, 1)
	sent := model.inputs.String()
	require.NotContains(t, sent, "停用")
	require.Contains(t, sent, "有效识别"+ocr)
	require.Contains(t, sent, "无父段扫描正文")
}

func TestWikiRewriteAfterExit(t *testing.T) {
	ctx := t.Context()
	reserve := func(s *wikiIngestService, ops []WikiPendingOp, attempt int) error {
		t.Helper()
		r := newWikiRun(s, ops)
		w := r.docs["doc"]
		require.NoError(t, w.prepare(ctx, "kb", "zh"))
		require.Equal(t, attempt, w.plan.ModelCalls)
		page, _, err := r.page(ctx, "concept/tide", []SlugUpdate{{KnowledgeID: "doc"}})
		require.NoError(t, err)
		q := wikiReq(page)
		granted, err := q.claimCorrection(page)
		require.NoError(t, err)
		require.Equal(t, attempt == 0, granted)
		return q.before(page, "wiki_page_modify", nil)
	}
	db := reopenAfterExit(t, func(db *gorm.DB) {
		seedRecoveryDocuments(t, db)
		s, ops := wikiTestClaim(t, db)
		require.NoError(t, reserve(s, ops, 0))
		require.NoError(t, reserve(s, ops, 1))
	})
	pending := repository.NewTaskPendingOpsRepository(db)
	require.NoError(t, db.Exec("UPDATE task_pending_ops SET claimed_at=? WHERE scope_id='kb'", time.Now().UTC().Add(-2*time.Hour)).Error)
	rows, err := pending.ClaimBatch(ctx, wikiTaskType, wikiTaskScope, "kb", 1, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	require.Len(t, rows, 1)
	s := &wikiIngestService{pendingRepo: pending}
	ops, _ := s.decodePendingRows(ctx, rows)
	require.NoError(t, reserve(s, ops, 2))
	require.ErrorIs(t, reserve(s, ops, 3), errWikiBudget)
}

func TestWikiLegacyFailureUsesPlanAttempt(t *testing.T) {
	db := recoverySQLite(t)
	ctx := t.Context()
	addAttempt := func(attempt int) {
		t.Helper()
		require.NoError(t, db.Create(&types.KnowledgeProcessingSpan{KnowledgeID: "doc", Attempt: attempt,
			SpanID: fmt.Sprintf("span-%d", attempt), Name: "parse", Status: "done"}).Error)
	}
	addAttempt(2)
	s, ops := wikiTestClaim(t, db)
	w := newWikiRun(s, ops).docs["doc"]
	require.Zero(t, w.op.Attempt)
	require.NoError(t, w.prepare(ctx, "kb", "zh"))
	require.Equal(t, 2, w.plan.SourceAttempt)
	addAttempt(3)
	w.op.claims[0].FailCount = wikiMaxFailRetries
	require.NoError(t, w.settle(ctx, "kb", true))
	var dead types.TaskDeadLetter
	require.NoError(t, db.Where("related_id=?", "doc").Take(&dead).Error)
	var payload WikiPendingOp
	require.NoError(t, json.Unmarshal(dead.Payload, &payload))
	require.Equal(t, 2, payload.Attempt)
	var doc types.Knowledge
	require.NoError(t, db.Take(&doc, "id=?", "doc").Error)
	require.Equal(t, types.ParseStatusFinalizing, doc.ParseStatus)
	require.Equal(t, 1, doc.PendingSubtasksCount)
}

func TestWikiWaitBudget(t *testing.T) {
	db := recoverySQLite(t)
	ctx := t.Context()
	s, ops := wikiTestClaim(t, db)
	for i := range 19 {
		w := newWikiRun(s, ops).docs["doc"]
		require.NoError(t, w.prepare(ctx, "kb", "zh"))
		w.waiting.Store(true)
		require.NoError(t, w.settle(ctx, "kb", true))
		require.Equal(t, i < 18, w.lockDeferred.Load())
		rows, err := s.pendingRepo.ClaimBatch(ctx, wikiTaskType, wikiTaskScope, "kb", 1, time.Now().Add(-time.Minute))
		require.NoError(t, err)
		require.Len(t, rows, 1)
		require.Equal(t, (i+1)/19, rows[0].FailCount)
		ops, _ = s.decodePendingRows(ctx, rows)
	}
	w := newWikiRun(s, ops).docs["doc"]
	require.NoError(t, w.prepare(ctx, "kb", "zh"))
	require.Equal(t, 18, w.plan.LockWaits)
	require.Zero(t, w.plan.ModelCalls)
}

func TestWikiMixedFailureDoesNotDeferLock(t *testing.T) {
	db := recoverySQLite(t)
	ctx := t.Context()
	s, ops := wikiTestClaim(t, db)
	w := newWikiRun(s, ops).docs["doc"]
	require.NoError(t, w.prepare(ctx, "kb", "zh"))
	w.waiting.Store(true)
	w.failed.Store(true)
	require.NoError(t, w.settle(ctx, "kb", true))
	require.False(t, w.lockDeferred.Load())
	var row types.TaskPendingOp
	require.NoError(t, db.Take(&row, w.op.dbID).Error)
	require.Equal(t, 1, row.FailCount)
}

type wikiSummaryRecorder struct {
	promptRecorder
	calls atomic.Int32
	stop  string
}

func (m *wikiSummaryRecorder) Chat(_ context.Context, msgs []chat.Message, _ *chat.ChatOptions) (*types.ChatResponse, error) {
	m.calls.Add(1)
	answer := "首段"
	if strings.Contains(msgs[0].Content, "末段标记") {
		answer = "末段标记"
	}
	if m.stop == "blank" {
		answer = " "
	}
	return &types.ChatResponse{Content: answer, FinishReason: m.stop}, nil
}

func TestWikiSegmentSummary(t *testing.T) {
	s := wikiIngestService{}
	for _, stop := range []string{"stop", "length", "blank"} {
		for _, parts := range [][]string{{"末段标记"}, {"第一段", "第二段", "末段标记"}} {
			m := &wikiSummaryRecorder{stop: stop}
			data := map[string]string{"Language": "zh"}
			out, err := s.wikiSummary(t.Context(), m, parts, data)
			if stop != "stop" {
				require.Error(t, err)
				require.Empty(t, out)
				continue
			}
			require.NoError(t, err)
			require.Equal(t, "末段标记", out)
			if len(parts) == 1 {
				require.EqualValues(t, 1, m.calls.Load())
			} else {
				require.EqualValues(t, 4, m.calls.Load())
				require.Equal(t, "首段\n\n首段\n\n末段标记", data["Content"])
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := wikiEachSegment(ctx, []string{"a", "b"}, func(context.Context, int, string) error { return errors.New("unexpected segment") })
	require.ErrorIs(t, err, context.Canceled)
}

type orderedWikiModel struct {
	promptRecorder
	tail       chan struct{}
	reductions atomic.Int32
}

func (*orderedWikiModel) TokenLimits() (int, int) { return 1536, 0 }

func (m *orderedWikiModel) Chat(ctx context.Context, msgs []chat.Message, _ *chat.ChatOptions) (*types.ChatResponse, error) {
	prompt := msgs[0].Content
	answer := "末段标记"
	switch {
	case strings.Contains(prompt, "首段提取"):
		select {
		case <-m.tail:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		answer = `{"entities":[{"slug":"entity/start","name":"验潮站"},{"slug":"entity/new","name":"旧站"}]}`
	case strings.Contains(prompt, "表尾提取"):
		close(m.tail)
		answer = `{"entities":[{"slug":"entity/end","name":"验潮站"},{"slug":"entity/tail","name":"末行实体"}]}`
	case strings.HasPrefix(prompt, "Summarize this section"):
		answer = strings.Repeat("摘要", 100)
		if strings.Contains(prompt, "末段标记") {
			answer += "末段标记"
		}
	case strings.HasPrefix(prompt, "Combine these ordered"):
		m.reductions.Add(1)
		if !strings.Contains(prompt, "末段标记") {
			answer = "其他段"
		}
	case !strings.Contains(prompt, "末段标记"):
		answer = `{"entities":[]}`
	}
	return &types.ChatResponse{Content: answer, FinishReason: "stop"}, nil
}

type priorWikiPages struct{ interfaces.WikiPageService }

func (priorWikiPages) FindSimilarPages(context.Context, string, string, []string, int) ([]*types.WikiPageLite, error) {
	return nil, nil
}
func (priorWikiPages) FindPagesByNormalizedTitles(_ context.Context, _, kind string, _ []string) ([]*types.WikiPageLite, error) {
	if kind == types.WikiPageTypeEntity {
		return []*types.WikiPageLite{{Title: "旧站", Slug: "entity/old", PageType: kind}}, nil
	}
	return nil, nil
}

func TestWikiSegmentOrderAndCompression(t *testing.T) {
	s := wikiIngestService{wikiService: priorWikiPages{}}
	m := &orderedWikiModel{tail: make(chan struct{})}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	prior := map[string]bool{"summary/ignore": true, "entity/old": true, "concept/a": true}
	require.Equal(t, "- concept/a\n- entity/old\n", previousWikiSlugs(prior))
	images := strings.Repeat("![](local://kb/photo.png)\n", 22)
	require.False(t, hasSufficientTextContent(images))
	text := images + "首段提取" + strings.Repeat("验潮水位记录。", 60) + "\n|地点|水位|\n|---|---|\n" + strings.Repeat("|站点|1|\n", 55) + "|表尾提取|2|"
	require.True(t, hasSufficientTextContent(text))
	parts := splitWikiContentSegments(text, wikiSegmentBudget(m))
	require.GreaterOrEqual(t, len(parts), 3)
	require.False(t, hasSufficientTextContent(parts[0]))
	batch := &WikiBatchContext{}
	_, _, items, err := s.wikiSegmentCandidates(ctx, m, "kb", parts, "zh", prior, batch)
	require.NoError(t, err)
	require.Len(t, items, 3)
	require.Equal(t, "验潮站", items["entity/start"].Name)
	require.Equal(t, "旧站", items["entity/old"].Name)
	require.Equal(t, "末行实体", items["entity/tail"].Name)
	parts = splitWikiContentSegments(strings.Repeat("潮", 4096)+"末段标记", wikiSegmentBudget(m))
	data := map[string]string{"Language": "zh"}
	out, err := s.wikiSummary(ctx, m, parts, data)
	require.NoError(t, err)
	require.Greater(t, m.reductions.Load(), int32(1))
	require.Contains(t, data["Content"], "末段标记")
	require.Equal(t, "末段标记", out)
}

func TestWikiReportedZero(t *testing.T) {
	db := recoverySQLite(t)
	s, ops := wikiTestClaim(t, db)
	r := newWikiRun(s, ops)
	ctx := t.Context()
	require.NoError(t, r.docs["doc"].prepare(ctx, "kb", "zh"))
	page, _, err := r.page(ctx, "shared", []SlugUpdate{{KnowledgeID: "doc"}})
	require.NoError(t, err)
	q := wikiReq(page)
	for i, usage := range []types.TokenUsage{{}, api.NewTokenUsage(nil, nil, new(0))} {
		require.NoError(t, q.before(page, "wiki_page_modify", nil))
		require.NoError(t, q.called(page, &types.ChatResponse{Usage: usage}, nil))
		var plan types.WikiIngestPlan
		require.NoError(t, db.Where("knowledge_id='doc'").Take(&plan).Error)
		require.EqualValues(t, i+1, plan.ModelCalls)
		require.EqualValues(t, i, plan.ReportedCalls)
		require.Zero(t, plan.Tokens)
	}
}

func TestWikiPlanReadsPerDocument(t *testing.T) {
	for _, count := range []int{1, 12} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			ctx := t.Context()
			db := recoverySQLite(t)
			s, ops := wikiTestClaim(t, db)
			reads := 0
			require.NoError(t, db.Callback().Query().After("gorm:query").Register("test:wiki-plan", func(tx *gorm.DB) {
				if tx.Statement.Table == "wiki_ingest_plans" {
					reads++
				}
			}))
			run := newWikiRun(s, ops)
			w := run.docs["doc"]
			require.NoError(t, w.prepare(ctx, "kb", "zh"))
			updates := make([]SlugUpdate, count)
			for i := range updates {
				updates[i] = SlugUpdate{Slug: fmt.Sprintf("concept/%d", i), Type: "concept", KnowledgeID: "doc"}
			}
			require.NoError(t, w.save(ctx, wikiMapped{Doc: &docIngestResult{KnowledgeID: "doc"}, Updates: updates}))
			pages := repository.NewWikiPageRepository(db)
			for _, u := range updates {
				pageCtx, active, err := run.page(ctx, u.Slug, []SlugUpdate{u})
				require.NoError(t, err)
				require.Len(t, active, 1)
				q := wikiReq(pageCtx)
				require.NoError(t, q.before(pageCtx, "wiki_page_modify", nil))
				require.NoError(t, q.called(pageCtx, &types.ChatResponse{Usage: types.TokenUsage{TotalTokens: 1}}, nil))
				require.NoError(t, pages.Create(pageCtx, &types.WikiPage{ID: u.Slug, Slug: u.Slug, Title: u.Slug,
					KnowledgeBaseID: "kb", Version: 1, Status: types.WikiPageStatusDraft, SourceRefs: types.StringArray{"doc"}}))
			}
			require.NoError(t, w.settle(ctx, "kb", false))
			require.Equal(t, 2, reads)
		})
	}
}

func TestWikiIndependentCompletion(t *testing.T) {
	db := recoverySQLite(t)
	ctx := t.Context()
	s, ops := wikiTestClaim(t, db)
	require.NoError(t, db.Exec(`INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status,enable_status,pending_subtasks_count)
 VALUES('second','kb','file','title2','file','finalizing','enabled',1)`).Error)
	payload, err := json.Marshal(WikiPendingOp{KnowledgeID: "second", Op: WikiOpIngest})
	require.NoError(t, err)
	require.NoError(t, s.pendingRepo.Enqueue(ctx, &types.TaskPendingOp{TaskType: wikiTaskType, Scope: wikiTaskScope, ScopeID: "kb", DedupKey: "second", Op: WikiOpIngest, Payload: payload}))
	rows, err := s.pendingRepo.ClaimBatch(ctx, wikiTaskType, wikiTaskScope, "kb", 2, time.Now().Add(-time.Minute))
	require.NoError(t, err)
	require.Len(t, rows, 1)
	more, _ := s.decodePendingRows(ctx, rows)
	ops = append(ops, more...)
	r := newWikiRun(s, ops)
	a, b := r.docs["doc"], r.docs["second"]
	for _, w := range []*wikiWork{a, b} {
		require.NoError(t, w.prepare(ctx, "kb", "zh"))
	}
	shared := []SlugUpdate{{KnowledgeID: "second"}, {KnowledgeID: "doc"}}
	r.expectPages(map[string][]SlugUpdate{"shared": shared, "slow": {{KnowledgeID: "doc"}}})
	page, _, err := r.page(ctx, "shared", shared)
	require.NoError(t, err)
	scope := api.Scope(page)
	require.Empty(t, scope.Document)
	require.Equal(t, []string{"doc", "second"}, scope.Documents)
	q := wikiReq(page)
	require.NoError(t, q.before(page, "wiki_page_modify", nil))
	require.NoError(t, q.called(page, &types.ChatResponse{Usage: types.TokenUsage{TotalTokens: 9}}, nil))
	var counts struct{ Calls, Tokens int }
	require.NoError(t, db.Raw("SELECT sum(model_calls) AS calls,sum(tokens) AS tokens FROM wiki_ingest_plans").Scan(&counts).Error)
	require.Equal(t, 1, counts.Calls)
	require.Equal(t, 9, counts.Tokens)
	require.NoError(t, q.markAbsent(page, "kb"))
	r.finishPage(ctx, "kb", shared)
	require.True(t, b.settled.Load())
	require.False(t, a.settled.Load())
	require.NoError(t, b.settle(ctx, "kb", false))
	require.NoError(t, db.Exec("UPDATE wiki_ingest_plans SET payload='invalid' WHERE knowledge_id='doc'").Error)
	reloaded := newWikiRun(s, ops)
	require.Error(t, reloaded.docs["doc"].prepare(ctx, "kb", "zh"))
	require.ErrorIs(t, reloaded.docs["second"].prepare(ctx, "kb", "zh"), repository.ErrClaimLost)
	var doc types.Knowledge
	require.NoError(t, db.Where("id='second'").Take(&doc).Error)
	require.Zero(t, doc.PendingSubtasksCount)
	require.Equal(t, types.ParseStatusCompleted, doc.ParseStatus)
}

func TestWikiSegmentRestart(t *testing.T) {
	db := recoverySQLite(t)
	s, ops := wikiTestClaim(t, db)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var calls [3]int
	parts := []string{"首段", "中段", "末段"}
	interrupted := errors.New("middle segment failed")
	run := func(first bool) ([]string, error) {
		t.Helper()
		r := newWikiRun(s, ops)
		w := r.docs["doc"]
		require.NoError(t, w.prepare(ctx, "kb", "zh"))
		out := make([]string, len(parts))
		saved := []chan struct{}{make(chan struct{}), make(chan struct{}), make(chan struct{})}
		err := wikiEachSegment(r.context(ctx, "", w), parts, func(ctx context.Context, i int, part string) error {
			if first && i != 2 {
				// Persist the tail before the head and interrupt only after both writes.
				select {
				case <-saved[(i+2)%3]:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			defer close(saved[i])
			q := wikiReq(ctx)
			var res wikiTemplateResult
			hit, err := q.mapStep(ctx, "model", "wiki_summary_segment", "prompt", nil, &res, false)
			if err != nil {
				return err
			}
			if !hit {
				calls[i]++
				if first && i == 1 {
					return interrupted
				}
				res = wikiTemplateResult{Content: part, FinishReason: "stop"}
				if _, err := q.mapStep(ctx, "model", "wiki_summary_segment", "prompt", nil, &res, true); err != nil {
					return err
				}
			}
			out[i] = res.Content
			return nil
		})
		return out, err
	}
	_, err := run(true)
	require.ErrorIs(t, err, interrupted)
	out, err := run(false)
	require.NoError(t, err)
	require.Equal(t, parts, out)
	require.Equal(t, [3]int{1, 2, 1}, calls)
}

type wikiScriptedModel struct {
	promptRecorder
	failures   []error
	answer     string
	cancel     context.CancelFunc
	truncated  bool
	inputBytes int
}

func (m *wikiScriptedModel) Chat(ctx context.Context, msgs []chat.Message, opts *chat.ChatOptions) (*types.ChatResponse, error) {
	response, err := m.promptRecorder.Chat(ctx, msgs, opts)
	for _, msg := range msgs {
		m.inputBytes += len(msg.Content)
	}
	if m.cancel != nil {
		m.cancel()
	}
	if len(m.failures) > 0 {
		err, m.failures = m.failures[0], m.failures[1:]
		return nil, err
	}
	if m.truncated {
		response.FinishReason = "length"
	}
	if m.answer != "" {
		response.Content = m.answer
	}
	return response, err
}

func TestWikiClassificationFailureLogs(t *testing.T) {
	ctx, logs := wikiLogContext(t)
	svc := &wikiIngestService{}
	provider := &api.HTTPError{StatusCode: 400, Body: "private-provider-error"}
	chunks := []*types.Chunk{{ID: "chunk", Content: "Tidal observations."}}
	for _, model := range []*wikiScriptedModel{
		{failures: []error{provider}},
		{answer: "private-invalid-json"},
		{answer: `{"citations":{"private-slug":["private-handle"]}}`},
	} {
		_, _, batches := svc.classifyChunkCitations(ctx, model, "tides", chunks, "en", nil)
		require.Equal(t, 1, batches)
	}
	updates := map[string][]SlugUpdate{"tides": {{Type: types.WikiPageTypeConcept}}}
	plan := svc.planBatchTaxonomy(ctx, &wikiScriptedModel{failures: []error{provider}}, &types.KnowledgeBase{ID: "kb"}, updates, "en")
	require.Empty(t, plan)
	require.NotContains(t, logs.String(), "private-")
	require.Contains(t, logs.String(), "citation batch 0 failed: http_status=400")
	require.Contains(t, logs.String(), "citation batch 0 parse failed: *json.SyntaxError")
	require.Contains(t, logs.String(), "citation batch 0 referenced unknown chunk handle")
	require.Contains(t, logs.String(), "taxonomy plan call failed (1 items): http_status=400")
}

func TestStructuredFormatRetryLimits(t *testing.T) {
	unsupported := &api.HTTPError{StatusCode: 400, Body: "response_format not supported"}
	unauthorized := &api.HTTPError{StatusCode: 401}
	invalid := &api.HTTPError{StatusCode: 400, Body: "response_format schema invalid"}
	otherParam := &api.HTTPError{StatusCode: 400, Body: `{"error":{"code":400,"param":"temperature","message":"response_format is unsupported"}}`}
	quota := &api.HTTPError{StatusCode: 429, Body: `{"error":{"code":"insufficient_quota"}}`}
	conv := &config.ConversationConfig{GenerateSummaryPrompt: "摘要", GenerateSummaryOutputFormat: "json"}
	s := knowledgeService{config: &config.Config{Conversation: conv}, chunkRepo: repository.NewChunkRepository(recoverySQLite(t))}
	for _, tc := range []struct {
		cause  error
		cancel bool
		calls  int
	}{{unsupported, false, 2}, {unsupported, true, 1}, {invalid, false, 1}, {unauthorized, false, 1}, {otherParam, false, 1}, {quota, false, 1}} {
		ctx, cancel := context.WithCancel(t.Context())
		m := &wikiScriptedModel{failures: []error{tc.cause}}
		if tc.cancel {
			m.cancel = cancel
		}
		_, err := s.getSummary(ctx, m, &types.Knowledge{ID: "doc"}, []*types.Chunk{{ID: "old", IsEnabled: true, ContentRevision: 1, Content: strings.Repeat("潮汐变化与月球引力有关。", 30)}})
		cancel()
		require.Len(t, m.formats, tc.calls)
		require.NotEmpty(t, m.formats[0])
		if tc.calls == 2 {
			require.NoError(t, err)
			require.Empty(t, m.formats[1])
		} else if tc.cancel {
			require.ErrorIs(t, err, context.Canceled)
		} else {
			require.ErrorIs(t, err, tc.cause)
		}
	}
	timeout := errors.New("upstream timeout")
	for _, failures := range [][]error{{unsupported, timeout, timeout}, {timeout, timeout, unsupported}, {invalid}, {unauthorized}, {otherParam}, {quota}, {context.Canceled}} {
		synctest.Test(t, func(t *testing.T) {
			m := &wikiScriptedModel{failures: failures}
			_, err := (&wikiIngestService{}).generateWithTemplateResult(t.Context(), m, types.WikiCandidateSlugPrompt, nil)
			require.ErrorIs(t, err, failures[len(failures)-1])
			require.Len(t, m.formats, len(failures))
			for i, format := range m.formats {
				require.Equal(t, i > 0 && failures[0] == unsupported, format == "")
			}
		})
	}
}

func TestWikiContinuationInputLimit(t *testing.T) {
	s := &wikiIngestService{}
	t.Setenv("WEKBGO_WIKI_REWRITE_MAX_INPUT_BYTES", "0")
	probe := &wikiScriptedModel{}
	_, err := s.generateWithTemplateResult(t.Context(), probe, types.WikiPageModifyUserPrompt, nil)
	require.NoError(t, err)
	require.Positive(t, probe.inputBytes)
	t.Setenv("WEKBGO_WIKI_REWRITE_MAX_INPUT_BYTES", fmt.Sprint(probe.inputBytes))
	m := &wikiScriptedModel{truncated: true}
	result, err := s.generateWithTemplateResult(t.Context(), m, types.WikiPageModifyUserPrompt, nil)
	require.ErrorIs(t, err, errRewriteBudget)
	require.Empty(t, result.Content)
	require.Len(t, m.formats, 1)
}

func TestWikiContributionContentMissingIsNotRewriteBudget(t *testing.T) {
	_, _, _, _, err := (&wikiIngestService{}).wikiWriteContributions(
		t.Context(), &types.WikiPage{}, nil, nil,
		[]types.WikiPageContribution{{KnowledgeID: "doc"}}, "concept", true,
	)
	require.ErrorIs(t, err, errWikiContributionContentMissing)
	require.NotErrorIs(t, err, errRewriteBudget)

	work := &wikiWork{}
	work.noteFailure(errWikiContributionContentMissing)
	require.Equal(t, "wiki_contribution_content_missing", work.resultFailureReason())
	work.noteFailure(errors.New("model unavailable"))
	require.Equal(t, "wiki_contribution_content_missing", work.resultFailureReason())
	work.noteFailure(errRewriteBudget)
	require.Equal(t, "wiki_rewrite_budget_exceeded", work.resultFailureReason())

	rewrite := &wikiWork{}
	rewrite.noteFailure(errRewriteBudget)
	require.Equal(t, "wiki_rewrite_budget_exceeded", rewrite.resultFailureReason())
}
