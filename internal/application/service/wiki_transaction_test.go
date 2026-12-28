package service

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestWikiSharedTransaction(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "wiki.db"), false, true, &gorm.Config{})
		require.NoError(t, err)
		defer closeDB()
		tx := db.Begin()
		defer tx.Rollback()
		checkWikiSharedTransaction(t, tx)
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("WEKBGO_DOCUMENT_TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("requires initialized disposable PostgreSQL")
		}
		db, err := gorm.Open(postgres.Open(dsn))
		require.NoError(t, err)
		pool, err := db.DB()
		require.NoError(t, err)
		defer pool.Close()
		tx := db.Begin()
		defer tx.Rollback()
		checkWikiSharedTransaction(t, tx)
	})
}

var errWikiTestWrite = errors.New("second wiki write failed")

func failSecondWikiWrite(table string) func(*gorm.DB) {
	writes := 0
	return func(tx *gorm.DB) {
		if tx.Statement.Table == table {
			writes++
			if writes == 2 {
				tx.AddError(errWikiTestWrite)
			}
		}
	}
}

const sharedWikiKB = "wiki-shared-test"

func createSharedWikiPage(t *testing.T, db *gorm.DB) (*wikiRun, []SlugUpdate) {
	t.Helper()
	ctx := t.Context()
	const kb = sharedWikiKB
	require.NoError(t, db.Exec("INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id,indexing_strategy) VALUES(?, 'shared','','',?)", kb, `{"wiki_enabled":true}`).Error)
	pending := repository.NewTaskPendingOpsRepository(db)
	svc := &wikiIngestService{pendingRepo: pending}
	updates := []SlugUpdate{}
	const slug = "concept/shared"
	for i, id := range []string{"wiki-first", "wiki-second"} {
		require.NoError(t, db.Exec(`INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status,enable_status,pending_subtasks_count)
 VALUES(?,?,'file',?,'file','finalizing','enabled',1)`, id, kb, id).Error)
		require.NoError(t, db.Exec(`INSERT INTO chunks(id,knowledge_base_id,knowledge_id,chunk_type,content,chunk_index,start_at,end_at,seq_id,is_enabled,index_status)
 VALUES(?,?,?,'text','正文',0,0,2,?,true,'ready')`, id, kb, id, 910001+i).Error)
		payload, err := json.Marshal(WikiPendingOp{KnowledgeID: id, Op: WikiOpIngest})
		require.NoError(t, err)
		require.NoError(t, pending.Enqueue(ctx, &types.TaskPendingOp{TaskType: wikiTaskType, Scope: wikiTaskScope, ScopeID: kb, DedupKey: id, Op: WikiOpIngest, Payload: payload}))
		updates = append(updates, SlugUpdate{KnowledgeID: id, Slug: slug, Type: "concept"})
	}
	stale := time.Now().Add(-time.Hour)
	rows, err := pending.ClaimBatch(ctx, wikiTaskType, wikiTaskScope, kb, 2, stale)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	ops, _ := svc.decodePendingRows(ctx, rows)
	run := newWikiRun(svc, ops)
	for _, u := range updates {
		w := run.docs[u.KnowledgeID]
		require.NoError(t, w.prepare(ctx, kb, "zh"))
		require.Nil(t, w.mapped.Doc)
		require.NoError(t, wikiReq(run.context(ctx, "", w)).before(ctx, "wiki_summary", nil))
		require.NoError(t, w.save(ctx, wikiMapped{Doc: &docIngestResult{KnowledgeID: u.KnowledgeID}, Updates: []SlugUpdate{u}}))
	}
	pageCtx, active, err := run.page(ctx, slug, updates)
	require.NoError(t, err)
	require.Len(t, active, 2)
	pages := repository.NewWikiPageRepository(db)
	write := func() error {
		return pages.Create(pageCtx, &types.WikiPage{ID: "page-shared", KnowledgeBaseID: kb, Slug: slug, Title: "共享", OutLinks: types.StringArray{"concept/target"}, Content: "正文", Version: 1, Status: types.WikiPageStatusDraft, SourceRefs: types.StringArray{"wiki-first", "wiki-second"}})
	}
	require.NoError(t, pages.Create(ctx, &types.WikiPage{ID: "link-target", KnowledgeBaseID: kb, Slug: "concept/target", Title: "目标", Version: 1}))
	count := func(model any, where string, want int64) {
		t.Helper()
		var n int64
		require.NoError(t, db.Model(model).Where(where).Count(&n).Error)
		require.Equal(t, want, n)
	}
	require.NoError(t, db.Callback().Update().After("gorm:update").Register("test:receipt", failSecondWikiWrite("wiki_ingest_page_progress")))
	require.ErrorIs(t, write(), errWikiTestWrite)
	count(&types.WikiPage{}, "id='page-shared'", 0)
	count(&types.WikiPageProgress{}, "slug='concept/shared' AND applied", 0)
	require.NoError(t, write())
	count(&types.WikiPageProgress{}, "slug='concept/shared' AND applied AND effects_done", 2)
	return run, updates
}

func resumeSharedWikiPage(t *testing.T, db *gorm.DB, updates []SlugUpdate) *wikiRun {
	t.Helper()
	ctx := t.Context()
	pending := repository.NewTaskPendingOpsRepository(db)
	svc := &wikiIngestService{pendingRepo: pending}
	rows, err := pending.ClaimBatch(ctx, wikiTaskType, wikiTaskScope, sharedWikiKB, 2, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	require.Len(t, rows, 2)
	ops, _ := svc.decodePendingRows(ctx, rows)
	run := newWikiRun(svc, ops)
	for _, u := range updates {
		w := run.docs[u.KnowledgeID]
		require.NoError(t, w.prepare(ctx, sharedWikiKB, "zh"))
		require.Equal(t, 1, w.plan.Attempts)
		require.Equal(t, 1, w.plan.ModelCalls)
		require.NotNil(t, w.mapped.Doc)
		require.Equal(t, u.KnowledgeID, w.mapped.Doc.KnowledgeID)
	}
	_, active, err := run.page(ctx, "concept/shared", updates)
	require.NoError(t, err)
	require.Empty(t, active)
	target, err := repository.NewWikiPageRepository(db).GetByID(ctx, "link-target")
	require.NoError(t, err)
	require.Equal(t, types.StringArray{"concept/shared"}, target.InLinks)
	return run
}

func checkWikiSharedTransaction(t *testing.T, db *gorm.DB) {
	t.Helper()
	ctx := t.Context()
	const kb = sharedWikiKB
	pending := repository.NewTaskPendingOpsRepository(db)
	stale := time.Now().Add(-time.Hour)
	run, updates := createSharedWikiPage(t, db)
	t.Run("create_and_filter_contributions", func(t *testing.T) { checkNewWikiContributions(t, db) })
	t.Run("replace_and_withdraw_one_source", func(t *testing.T) { checkWikiContributionIsolation(t, db) })
	require.NoError(t, run.release(ctx))
	run = resumeSharedWikiPage(t, db, updates)
	require.NoError(t, db.SavePoint("before_publish").Error)
	for _, change := range []string{
		"UPDATE wiki_pages SET content='manual',version=version+1 WHERE id='page-shared'",
		"UPDATE wiki_pages SET id='recreated' WHERE id='page-shared'",
	} {
		require.NoError(t, db.Exec(change).Error)
		require.ErrorIs(t, run.docs["wiki-first"].settle(ctx, kb, false), gorm.ErrRecordNotFound)
		require.NoError(t, db.RollbackTo("before_publish").Error)
	}
	checkWikiHandoff(t, db, run, updates)
	require.NoError(t, db.RollbackTo("before_publish").Error)
	// Discard in-memory settlement flags after rolling the transaction back.
	require.NoError(t, db.Exec("UPDATE task_pending_ops SET claimed_at=NULL WHERE scope_id=?", kb).Error)
	run = resumeSharedWikiPage(t, db, updates)
	count := func(model any, where string, want int64) {
		t.Helper()
		var n int64
		require.NoError(t, db.Model(model).Where(where).Count(&n).Error)
		require.Equal(t, want, n)
	}
	require.NoError(t, run.release(ctx))
	drain := func() error {
		_, err := pending.(interfaces.TaskPendingOpsDrainer).DrainUnclaimedAndRelease(ctx, wikiTaskType, wikiTaskScope, kb, WikiOpIngest, stale)
		return err
	}

	require.NoError(t, db.Callback().Create().After("gorm:create").Register("test:archive", failSecondWikiWrite("wiki_ingest_results")))
	require.ErrorIs(t, drain(), errWikiTestWrite)
	count(&types.WikiIngestResult{}, "knowledge_base_id='wiki-shared-test'", 0)
	count(&types.TaskPendingOp{}, "scope_id='wiki-shared-test'", 2)
	count(&types.WikiIngestPlan{}, "knowledge_base_id='wiki-shared-test'", 2)
	count(&types.Knowledge{}, "knowledge_base_id='wiki-shared-test' AND pending_subtasks_count=1", 2)
	require.NoError(t, drain())
	count(&types.WikiIngestResult{}, "knowledge_base_id='wiki-shared-test' AND wiki_status='partial' AND snapshot<>''", 2)
	count(&types.TaskPendingOp{}, "scope_id='wiki-shared-test'", 0)
	count(&types.Knowledge{}, "knowledge_base_id='wiki-shared-test' AND pending_subtasks_count=0", 2)
	require.NoError(t, db.SavePoint("legacy").Error)
	checkLegacyWikiRetry(t, db, kb, drain)
	require.NoError(t, db.RollbackTo("legacy").Error)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		checkWikiRetryDelivery(t, tx, kb)
		return nil
	}))
}

func checkNewWikiContributions(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.SavePoint("new_contributions").Error)
	defer func() { require.NoError(t, db.RollbackTo("new_contributions").Error) }()
	ctx := t.Context()
	const kb, slug = sharedWikiKB, "concept/new-hub"
	pages := repository.NewWikiPageRepository(db)
	svc := &wikiIngestService{
		wikiService:  NewWikiPageService(pages, nil, nil, nil, nil),
		knowledgeSvc: &knowledgeService{repo: repository.NewKnowledgeRepository(db)},
		chunkRepo:    repository.NewChunkRepository(db),
	}
	updates := []SlugUpdate{}
	for _, id := range []string{"wiki-first", "wiki-second"} {
		u := SlugUpdate{Slug: slug, Type: "concept", KnowledgeID: id, SourceRef: id + "|旧标题", DocTitle: "旧标题",
			DocSummary: "说明" + id, SourceChunks: []string{id}}
		u.Item.Name = "共享概念"
		updates = append(updates, u)
	}
	t.Setenv("WEKBGO_WIKI_HUB_MAX_SOURCES", "2")
	model := &wikiScriptedModel{}
	var result *types.WikiPage
	failedCtx := repository.WithWikiPageCommit(ctx, repository.WikiPageCommit{After: func(*gorm.DB, *types.WikiPage) error { return errWikiTestWrite }})
	_, _, _, _, err := svc.reduceSlugUpdatesOnce(failedCtx, model, kb, slug, updates, svc.newWikiBatchContext(kb, nil), &result)
	require.ErrorIs(t, err, errWikiTestWrite)
	var n int64
	require.NoError(t, db.Model(&types.WikiPageContribution{}).Where("page_id=?", result.ID).Count(&n).Error)
	require.Zero(t, n)
	_, err = pages.GetBySlug(ctx, kb, slug)
	require.ErrorIs(t, err, repository.ErrWikiPageNotFound)
	changed, _, _, _, err := svc.reduceSlugUpdatesOnce(ctx, model, kb, slug, updates, svc.newWikiBatchContext(kb, nil), &result)
	require.NoError(t, err)
	require.True(t, changed)
	require.Empty(t, model.formats)
	page, err := svc.wikiService.GetPageBySlug(ctx, kb, slug)
	require.NoError(t, err)
	require.Empty(t, page.Content)
	require.Len(t, page.Contributions, 2)
	require.ElementsMatch(t, []string{"wiki-first", "wiki-second"}, page.ChunkRefs)
	require.NoError(t, db.Exec("UPDATE knowledges SET title='当前标题' WHERE id='wiki-second'").Error)
	for _, change := range []string{"enable_status='disabled'", "enable_status='enabled',version_stage=true", "version_stage=false,deleted_at=CURRENT_TIMESTAMP"} {
		require.NoError(t, db.Exec("UPDATE knowledges SET "+change+" WHERE id='wiki-first'").Error)
		filtered, err := svc.wikiService.FilterReadablePage(ctx, kb, page)
		require.NoError(t, err)
		require.Equal(t, types.StringArray{"wiki-second|当前标题"}, filtered.SourceRefs)
		require.Equal(t, types.StringArray{"wiki-second"}, filtered.ChunkRefs)
		require.Len(t, filtered.Contributions, 1)
		require.Equal(t, "当前标题", filtered.Contributions[0].Title)
		raw, err := json.Marshal(filtered)
		require.NoError(t, err)
		require.NotContains(t, string(raw), "wiki-first")
		require.NotContains(t, string(raw), "旧标题")
		require.Len(t, page.SourceRefs, 2)
	}
}

func checkWikiContributionIsolation(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.SavePoint("before_contribution").Error)
	defer func() { require.NoError(t, db.RollbackTo("before_contribution").Error) }()
	t.Setenv("WEKBGO_WIKI_HUB_MAX_SOURCES", "2")
	t.Setenv("WEKBGO_WIKI_HUB_MAX_BYTES", "65536")
	ctx := t.Context()
	const kb, slug = sharedWikiKB, "concept/observation"
	const content = "潮汐资料\n\n![观测图](resource://station.png)"
	pages := repository.NewWikiPageRepository(db)
	svc := &wikiIngestService{
		wikiService:  NewWikiPageService(pages, nil, nil, nil, nil),
		knowledgeSvc: &knowledgeService{repo: repository.NewKnowledgeRepository(db)},
		chunkRepo:    repository.NewChunkRepository(db),
	}
	page := &types.WikiPage{ID: "observation", KnowledgeBaseID: kb, Slug: slug, PageType: types.WikiPageTypeConcept,
		Title: "观测", Content: content, Version: 1, Status: types.WikiPageStatusPublished}
	require.NoError(t, pages.Create(ctx, page))
	apply := func(updates ...SlugUpdate) *types.WikiPage {
		t.Helper()
		var result *types.WikiPage
		changed, _, failed, deferred, err := svc.reduceSlugUpdatesOnce(ctx, nil, kb, slug, updates, svc.newWikiBatchContext(kb, nil), &result)
		require.NoError(t, err)
		require.True(t, changed)
		require.False(t, failed || deferred)
		got, err := svc.wikiService.GetPageBySlug(ctx, kb, slug)
		require.NoError(t, err)
		require.Equal(t, content, got.Content)
		require.Equal(t, page.Version, got.Version)
		return got
	}
	a := SlugUpdate{Slug: slug, Type: "concept", KnowledgeID: "wiki-first", SourceRef: "wiki-first|甲", DocTitle: "甲",
		DocSummary: "旧记录", SourceChunks: []string{"wiki-first"}}
	b := SlugUpdate{Slug: slug, Type: "concept", KnowledgeID: "wiki-second", SourceRef: "wiki-second|乙", DocTitle: "乙",
		DocSummary: "乙站![潮位](resource://tide.png)", SourceChunks: []string{"wiki-second"}}
	first := apply(a, b)
	require.Len(t, first.Contributions, 2)
	retained := first.Contributions[1]
	require.Equal(t, b.KnowledgeID, retained.KnowledgeID)
	require.Equal(t, b.DocSummary, retained.Content)
	require.Equal(t, types.StringArray{"wiki-second"}, retained.ChunkRefs)
	withdraw := SlugUpdate{Slug: slug, Type: "retract", ExpectedPageID: page.ID, KnowledgeID: a.KnowledgeID}
	a.DocSummary = "更新后的记录"
	a.DocTitle, a.SourceRef = "甲站", "wiki-first|甲站"
	updated := apply(withdraw, a)
	require.ElementsMatch(t, types.StringArray{a.SourceRef, b.SourceRef}, updated.SourceRefs)
	require.Len(t, updated.Contributions, 2)
	require.Equal(t, a.DocSummary, updated.Contributions[0].Content)
	require.Equal(t, retained, updated.Contributions[1])
	remaining := apply(withdraw)
	require.Equal(t, types.StringArray{b.SourceRef}, remaining.SourceRefs)
	require.Contains(t, remaining.ChunkRefs, b.SourceChunks[0])
	require.Equal(t, []types.WikiPageContribution{retained}, remaining.Contributions)
	var count int64
	require.NoError(t, db.Model(&types.WikiPageContribution{}).Where("page_id=?", page.ID).Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func checkLegacyWikiRetry(t *testing.T, db *gorm.DB, kb string, drain func() error) {
	t.Helper()
	ctx := t.Context()
	const id = "wiki-first"
	require.NoError(t, db.Where("knowledge_id=?", id).Delete(&types.WikiIngestResult{}).Error)
	payload, err := json.Marshal(WikiPendingOp{Op: WikiOpIngest, KnowledgeID: id, Language: "en"})
	require.NoError(t, err)
	letter := types.TaskDeadLetter{TaskType: wikiTaskType, Scope: wikiTaskScope, ScopeID: kb, RelatedID: id,
		Payload: payload, FailedAt: time.Now().UTC().Add(time.Minute), FailCount: 5, LastError: "private detail"}
	require.NoError(t, db.Create(&letter).Error)
	queue := &wikiRetryDelivery{}
	queue.calls.Store(1)
	progress := NewDocumentProgressService(db, queue)
	retry := func() error {
		_, err := progress.RetryWikiDocuments(ctx, kb, []string{id}, nil, nil)
		return err
	}
	list := func(total int64) *types.WikiDocuments {
		docs, err := progress.WikiDocuments(ctx, kb, "failed", 1, 10)
		require.NoError(t, err)
		require.EqualValues(t, total, docs.Total)
		return docs
	}
	row := list(1).Documents[0]
	require.True(t, row.CanRetry)
	require.EqualValues(t, 5, row.FailCount)
	require.Empty(t, row.LastError)
	require.NoError(t, db.SavePoint("changed").Error)
	require.NoError(t, db.Exec("UPDATE chunks SET updated_at=? WHERE knowledge_id=?", letter.FailedAt.Add(time.Hour), id).Error)
	list(0)
	require.ErrorIs(t, retry(), ErrWikiRetryUnavailable)
	require.NoError(t, db.RollbackTo("changed").Error)
	require.NoError(t, retry())
	list(0)
	require.NoError(t, drain())
	require.True(t, list(1).Documents[0].CanRetry)
	require.NoError(t, db.Delete(&letter).Error)
	require.NoError(t, retry())
	var plan types.WikiIngestPlan
	require.NoError(t, db.Where("knowledge_id=?", id).Take(&plan).Error)
	require.Equal(t, "en", plan.Language)
	require.Empty(t, plan.Payload)
	require.NotEmpty(t, plan.SourceRevision)
}

type wikiRetryDelivery struct{ calls atomic.Int32 }

func (q *wikiRetryDelivery) Enqueue(*asynq.Task, ...asynq.Option) (*asynq.TaskInfo, error) {
	if q.calls.Add(1) == 1 {
		return nil, errors.New("queue unavailable")
	}
	return &asynq.TaskInfo{}, nil
}

func checkWikiRetryDelivery(t *testing.T, db *gorm.DB, kb string) {
	t.Helper()
	q := &wikiRetryDelivery{}
	progress := NewDocumentProgressService(db, q)
	retry := func(ids ...string) (int, error) {
		return progress.RetryWikiDocuments(t.Context(), kb, ids, nil, nil)
	}
	list := func() []types.WikiDocument {
		t.Helper()
		result, err := progress.WikiDocuments(t.Context(), kb, "", 1, 10)
		require.NoError(t, err)
		require.Len(t, result.Documents, 2)
		return result.Documents
	}
	for _, doc := range list() {
		require.True(t, doc.CanRetry)
		require.Equal(t, "partial", doc.WikiStatus)
		require.Equal(t, 1, doc.PagesTotal)
	}
	require.NoError(t, db.SavePoint("before_version").Error)
	require.NoError(t, db.Create(&types.KnowledgeProcessingSpan{KnowledgeID: "wiki-second", Attempt: 1, SpanID: "replacement", Name: "parse", Status: "done"}).Error)
	replacement := list()[1]
	require.Equal(t, "not_started", replacement.WikiStatus)
	require.False(t, replacement.CanRetry)
	require.Zero(t, replacement.PagesTotal)
	require.NoError(t, db.RollbackTo("before_version").Error)
	require.NoError(t, db.Exec("INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES('other-wiki','other','','')").Error)
	for _, tc := range []struct{ query, reason string }{
		{"UPDATE knowledges SET knowledge_base_id='other-wiki' WHERE id='wiki-second'", ""},
		{"UPDATE knowledges SET version_stage=true WHERE id='wiki-second'", ""},
		{"UPDATE chunks SET content_revision=content_revision+1 WHERE knowledge_id='wiki-second'", ""},
		{"UPDATE chunks SET index_status='pending' WHERE knowledge_id='wiki-second'", "no non-empty ready body chunks"},
		{"UPDATE chunks SET content=' \t\n\u3000' WHERE knowledge_id='wiki-second'", "no non-empty ready body chunks"},
		{
			`INSERT INTO chunks(id,knowledge_base_id,knowledge_id,chunk_type,content,chunk_index,start_at,end_at,seq_id,is_enabled,index_status)
 VALUES('wiki-extra','wiki-shared-test','wiki-second','text','extra',1,2,7,910003,true,'pending')`,
			"source chunks are not fully indexed",
		},
	} {
		require.NoError(t, db.SavePoint("before_change").Error)
		require.NoError(t, db.Exec(tc.query).Error)
		n, err := retry("wiki-first", "wiki-second")
		require.Error(t, err, tc.query)
		if tc.reason != "" {
			require.ErrorIs(t, err, ErrWikiRetryUnavailable)
			require.ErrorContains(t, err, tc.reason)
		}
		require.Zero(t, n)
		var count int64
		require.NoError(t, db.Model(&types.TaskPendingOp{}).Where("scope_id=?", kb).Count(&count).Error)
		require.Zero(t, count)
		require.NoError(t, db.RollbackTo("before_change").Error)
	}
	require.Zero(t, q.calls.Load())
	n, err := retry("wiki-first", "wiki-first")
	require.ErrorContains(t, err, "queue unavailable")
	require.Equal(t, 1, n)
	var first types.TaskPendingOp
	require.NoError(t, db.Where("scope_id=?", kb).Take(&first).Error)
	require.False(t, list()[0].CanRetry)
	require.NoError(t, db.Model(&first).Update("enqueued_at", time.Now().UTC().Add(-time.Hour)).Error)
	require.True(t, list()[0].CanRetry)
	n, err = retry("wiki-first")
	require.NoError(t, err)
	require.Equal(t, 1, n)
	var pending []types.TaskPendingOp
	require.NoError(t, db.Where("scope_id=?", kb).Find(&pending).Error)
	require.Len(t, pending, 1)
	require.Equal(t, first.ID, pending[0].ID)
	var receipt types.WikiPageProgress
	require.NoError(t, db.Where("pending_op_id=?", first.ID).Take(&receipt).Error)
	require.True(t, receipt.Applied && receipt.EffectsDone)
	require.NoError(t, db.Model(&first).Update("claimed_at", time.Now()).Error)
	require.False(t, list()[0].CanRetry)
	_, err = retry("wiki-first")
	require.ErrorIs(t, err, ErrWikiRetryUnavailable)
	require.EqualValues(t, 2, q.calls.Load())
}

func TestWikiConcurrentRetry(t *testing.T) {
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "retry.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	run, _ := createSharedWikiPage(t, db)
	ctx := t.Context()
	require.NoError(t, run.release(ctx))
	drainer := repository.NewTaskPendingOpsRepository(db).(interfaces.TaskPendingOpsDrainer)
	_, err = drainer.DrainUnclaimedAndRelease(ctx, wikiTaskType, wikiTaskScope, sharedWikiKB, WikiOpIngest, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	queue := &wikiRetryDelivery{}
	progress := NewDocumentProgressService(db, queue)
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, err := progress.RetryWikiDocuments(ctx, sharedWikiKB, []string{"wiki-first"}, nil, nil)
			results <- err
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a == nil {
		a, b = b, a
	}
	require.ErrorContains(t, a, "queue unavailable")
	require.NoError(t, b)
	for _, model := range []any{&types.TaskPendingOp{}, &types.WikiIngestPlan{}, &types.WikiPageProgress{}} {
		var n int64
		require.NoError(t, db.Model(model).Count(&n).Error)
		require.EqualValues(t, 1, n)
	}
}

func TestWikiUnknownPlanVersion(t *testing.T) {
	db := recoverySQLite(t)
	s, ops := wikiTestClaim(t, db)
	ctx := t.Context()
	require.NoError(t, newWikiRun(s, ops).docs["doc"].prepare(ctx, "kb", "zh"))
	require.NoError(t, db.Exec("UPDATE wiki_ingest_plans SET format_version=99,payload='preserve' WHERE knowledge_id='doc'").Error)
	require.ErrorIs(t, newWikiRun(s, ops).docs["doc"].prepare(ctx, "kb", "zh"), errWikiPageSourceChanged)
	var plan types.WikiIngestPlan
	require.NoError(t, db.Take(&plan).Error)
	require.Equal(t, 99, plan.FormatVersion)
	require.Equal(t, "preserve", plan.Payload)
}

func TestWikiPausedRetractsOnlyDiscardManualPages(t *testing.T) {
	db := recoverySQLite(t)
	ctx := t.Context()
	pages := repository.NewWikiPageRepository(db)
	svc := &wikiIngestService{pendingRepo: repository.NewTaskPendingOpsRepository(db), wikiService: NewWikiPageService(pages, nil, nil, nil, nil)}
	for _, id := range []string{"pipeline", "user", "revert", "hub"} {
		page := &types.WikiPage{ID: id, KnowledgeBaseID: "kb", Slug: "concept/" + id, Title: id, PageType: "concept", Version: 1,
			LastEditSource: id, SourceRefs: types.StringArray{id + "|资料"}, Status: types.WikiPageStatusPublished}
		if id == "hub" {
			page.LastEditSource = types.WikiEditSourceUser
			page.ContributionVersion = 1
		}
		require.NoError(t, pages.Create(ctx, page))
	}
	var rows []types.TaskPendingOp
	add := func(key, page string) {
		op := WikiRetractPayload{KnowledgeID: key, KnowledgeBaseID: "kb"}
		if page != "" {
			op.PageIDs = map[string]string{"concept/" + page: page}
		}
		raw, err := json.Marshal(op)
		require.NoError(t, err)
		rows = append(rows, types.TaskPendingOp{TaskType: wikiTaskType, Scope: wikiTaskScope, ScopeID: "kb", DedupKey: key, Op: WikiOpRetract, Payload: raw})
	}
	for range 500 {
		add("retained", "pipeline")
	}
	add("user", "user")
	add("revert", "revert")
	add("hub", "hub")
	add("pipeline", "")
	add("claimed", "user")
	now := time.Now().UTC()
	rows[len(rows)-1].ClaimedAt = &now
	add("claimed", "user")
	require.NoError(t, db.CreateInBatches(rows, 50).Error)
	require.NoError(t, svc.discardUnsafeManualRetracts(ctx, "kb"))
	var remaining []string
	require.NoError(t, db.Model(&types.TaskPendingOp{}).Order("id").Pluck("dedup_key", &remaining).Error)
	require.Len(t, remaining, 504)
	require.Equal(t, []string{"hub", "pipeline", "claimed", "claimed"}, remaining[500:])
}

func TestWikiDrainAcrossBatch(t *testing.T) {
	db := recoverySQLite(t)
	require.NoError(t, db.Exec("UPDATE knowledges SET pending_subtasks_count=2 WHERE id='doc'").Error)
	row := types.TaskPendingOp{TaskType: wikiTaskType, Scope: wikiTaskScope, ScopeID: "kb", DedupKey: "doc", Op: WikiOpIngest, Payload: []byte(`{"knowledge_id":"doc","op":"ingest"}`)}
	batch := make([]types.TaskPendingOp, 501)
	for i := range batch {
		batch[i] = row
	}
	require.NoError(t, db.CreateInBatches(batch, 50).Error)
	// Insert after the first deletion. This delivery must survive the second scan.
	late := row
	late.DedupKey = "late"
	late.Payload = []byte(`{"knowledge_id":"late","op":"ingest"}`)
	require.NoError(t, db.Callback().Delete().After("gorm:delete").Register("test:late", func(tx *gorm.DB) {
		if tx.Statement.Table == "task_pending_ops" && late.ID == 0 {
			tx.AddError(tx.Session(&gorm.Session{NewDB: true}).Create(&late).Error)
		}
	}))
	row.Op = WikiOpRetract
	row.Payload = []byte(`{"knowledge_id":"doc","op":"retract"}`)
	require.NoError(t, db.Create(&row).Error)
	drainer := repository.NewTaskPendingOpsRepository(db).(interfaces.TaskPendingOpsDrainer)
	keys, err := drainer.DrainUnclaimedAndRelease(t.Context(), wikiTaskType, wikiTaskScope, "kb", WikiOpIngest, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	require.Equal(t, []string{"doc"}, keys)
	var pending []types.TaskPendingOp
	require.NoError(t, db.Find(&pending).Error)
	require.Len(t, pending, 2)
	require.NotZero(t, late.ID)
	require.ElementsMatch(t, []int64{row.ID, late.ID}, []int64{pending[0].ID, pending[1].ID})
	var doc types.Knowledge
	require.NoError(t, db.Where("id='doc'").Take(&doc).Error)
	require.EqualValues(t, 1, doc.PendingSubtasksCount)
}

// Exit without releasing either lease or closing the SQLite pool. The next
// worker must recover both committed receipts and publish the shared page once.
func TestWikiProcessRecovery(t *testing.T) {
	db := reopenAfterExit(t, func(db *gorm.DB) { createSharedWikiPage(t, db) })
	require.NoError(t, db.Exec("UPDATE task_pending_ops SET claimed_at=? WHERE scope_id=?", time.Now().UTC().Add(-2*time.Hour), sharedWikiKB).Error)
	updates := []SlugUpdate{{KnowledgeID: "wiki-first"}, {KnowledgeID: "wiki-second"}}
	run := resumeSharedWikiPage(t, db, updates)
	checkWikiHandoff(t, db, run, updates)
}

func checkWikiHandoff(t *testing.T, db *gorm.DB, run *wikiRun, updates []SlugUpdate) {
	t.Helper()
	for _, u := range updates {
		require.NoError(t, run.docs[u.KnowledgeID].settle(t.Context(), sharedWikiKB, false))
	}
	var n int64
	require.NoError(t, db.Model(&types.TaskPendingOp{}).Where("scope_id=? AND task_type=? AND op=? AND dedup_key=?", sharedWikiKB, wikiFinalizeTaskType, wikiFinalizeOpSlug, "concept/shared").Count(&n).Error)
	require.EqualValues(t, 1, n)
	require.NoError(t, db.Model(&types.WikiIngestResult{}).Where("knowledge_base_id=? AND pages_done=1 AND wiki_status='completed'", sharedWikiKB).Count(&n).Error)
	require.EqualValues(t, 2, n)
}
