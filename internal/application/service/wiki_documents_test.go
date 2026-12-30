package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestWikiDocumentsCurrentRevision(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "wiki.db"), false, true, &gorm.Config{})
		require.NoError(t, err)
		defer closeDB()
		checkWikiDocumentsCurrentRevision(t, db)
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
		require.NoError(t, tx.Error)
		defer tx.Rollback()
		checkWikiDocumentsCurrentRevision(t, tx)
	})
}

func checkWikiDocumentsCurrentRevision(t *testing.T, db *gorm.DB) {
	t.Helper()
	ctx := t.Context()
	const kb, otherKB = "k074-documents", "k074-other"
	for _, id := range []string{kb, otherKB, "k074-deleted-kb"} {
		require.NoError(t, db.Exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id,indexing_strategy)
 VALUES(?,?,'','',?)`, id, id, `{"wiki_enabled":true}`).Error)
	}
	ids := []string{"a-stale", "b-failed", "c-partial", "d-no-revision", "e-old-attempt", "f-other-archive", "g-pending", "h-empty", "i-completed", "z-staged", "z-deleted", "z-other-kb", "z-deleted-kb", "z-faq"}
	revisions := make(map[string]string)
	for i, suffix := range ids {
		id := "k074-" + suffix
		docKB := kb
		if suffix == "z-other-kb" {
			docKB = otherKB
		} else if suffix == "z-deleted-kb" {
			docKB = "k074-deleted-kb"
		}
		require.NoError(t, db.Exec(`INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status,file_hash,file_path)
 VALUES(?,?,'file',?,'file','completed',?,?)`, id, docKB, id, `hash/"`+id, "/docs/"+id).Error)
		require.NoError(t, db.Create(&types.KnowledgeProcessingSpan{KnowledgeID: id, Attempt: 1, SpanID: id, Name: "parse", Status: "done"}).Error)
		if suffix != "h-empty" {
			for j := 1; j >= 0; j-- {
				require.NoError(t, db.Exec(`INSERT INTO chunks(id,knowledge_base_id,knowledge_id,content,chunk_index,start_at,end_at,seq_id,is_enabled,content_revision,updated_at)
 VALUES(?,?,?,'content',?,0,7,?,?,?,?)`, fmt.Sprintf("%s-%d", id, j), docKB, id, j, 740000+i*2+j, j == 0, j, time.Date(2026, 12, 28, 1, 2, 3, 123456000, time.UTC)).Error)
			}
		}
		var doc types.Knowledge
		require.NoError(t, db.Where("id=?", id).Take(&doc).Error)
		revision, err := documentRevision(db, &doc)
		require.NoError(t, err)
		revisions[id] = revision
	}
	archive := func(id, archiveKB, revision, status string, attempt int, updatedAt time.Time) {
		t.Helper()
		require.NoError(t, db.Create(&types.WikiIngestResult{KnowledgeBaseID: archiveKB, KnowledgeID: "k074-" + id, SourceAttempt: attempt, SourceRevision: revision, WikiStatus: status,
			Attempts: 2, FailCount: 3, ModelCalls: 4, ReportedCalls: 3, Tokens: 100, PageRetries: 1, PagesDone: 1, PagesTotal: 2, LastError: "archived failure", Snapshot: "private recovery snapshot", UpdatedAt: updatedAt}).Error)
	}
	now := time.Now().UTC()
	archive("a-stale", kb, revisions["k074-a-stale"], "failed", 1, now)
	require.NoError(t, db.Exec("UPDATE chunks SET content_revision=content_revision+1 WHERE knowledge_id=?", "k074-a-stale").Error)
	// Even a newer legacy dead letter must not revive an invalidated archive.
	require.NoError(t, db.Create(&types.TaskDeadLetter{TaskType: wikiTaskType, Scope: wikiTaskScope, ScopeID: kb, RelatedID: "k074-a-stale",
		Payload: []byte(`{"op":"ingest","knowledge_id":"k074-a-stale","attempt":1}`), FailedAt: now.Add(time.Hour), FailCount: 5}).Error)
	archive("b-failed", kb, "older-revision", "partial", 1, now.Add(time.Hour))
	archive("b-failed", kb, revisions["k074-b-failed"], "failed", 1, now)
	archive("c-partial", kb, "older-revision", "failed", 1, now.Add(-time.Hour))
	archive("c-partial", kb, revisions["k074-c-partial"], "partial", 1, now)
	archive("d-no-revision", kb, "", "failed", 1, now)
	archive("e-old-attempt", kb, revisions["k074-e-old-attempt"], "failed", 0, now)
	archive("f-other-archive", otherKB, revisions["k074-f-other-archive"], "failed", 1, now)
	archive("g-pending", kb, "old-revision", "failed", 1, now)
	archive("i-completed", kb, revisions["k074-i-completed"], "completed", 1, now)
	for _, id := range []string{"z-staged", "z-deleted", "z-faq"} {
		archive(id, kb, revisions["k074-"+id], "failed", 1, now)
	}
	require.NoError(t, db.Exec("UPDATE knowledges SET version_stage=true WHERE id='k074-z-staged'").Error)
	require.NoError(t, db.Exec("UPDATE knowledges SET deleted_at=? WHERE id='k074-z-deleted'", now).Error)
	require.NoError(t, db.Exec("UPDATE knowledges SET type='faq' WHERE id='k074-z-faq'").Error)
	require.NoError(t, db.Exec("UPDATE knowledge_bases SET deleted_at=? WHERE id='k074-deleted-kb'", now).Error)
	payload := []byte(`{"op":"ingest","knowledge_id":"k074-g-pending","attempt":1}`)
	for range 2 {
		job := types.TaskPendingOp{TaskType: wikiTaskType, Scope: wikiTaskScope, ScopeID: kb, DedupKey: "k074-g-pending", Op: WikiOpIngest, Payload: payload, EnqueuedAt: now}
		require.NoError(t, db.Create(&job).Error)
		require.NoError(t, db.Create(&types.WikiIngestPlan{PendingOpID: job.ID, KnowledgeBaseID: kb, KnowledgeID: job.DedupKey, SourceAttempt: 1, SourceRevision: revisions[job.DedupKey], FormatVersion: 1, UpdatedAt: now}).Error)
		require.NoError(t, db.Create(&[]types.WikiPageProgress{
			{PendingOpID: job.ID, Slug: "applied", Applied: true, Attempts: 2},
			{PendingOpID: job.ID, Slug: "handed", Applied: true, EffectsDone: true, HandedOff: true, Attempts: 3},
			{PendingOpID: job.ID, Slug: "waiting"},
		}).Error)
	}
	progress := NewDocumentProgressService(db, nil)
	all, err := progress.WikiDocuments(ctx, kb, "", 1, 100)
	require.NoError(t, err)
	require.EqualValues(t, 9, all.Total)
	require.EqualValues(t, 2, all.FailedTotal)
	require.Len(t, all.Documents, 9)
	for i, row := range all.Documents {
		require.Equal(t, "k074-"+ids[i], row.KnowledgeID)
	}
	for _, i := range []int{0, 3, 4, 5, 7} {
		row := all.Documents[i]
		require.Equal(t, "not_started", row.WikiStatus, row.KnowledgeID)
		require.False(t, row.CanRetry, row.KnowledgeID)
		require.Nil(t, row.WikiUpdatedAt, row.KnowledgeID)
		require.Zero(t, row.PagesTotal, row.KnowledgeID)
		require.Zero(t, row.ModelCalls, row.KnowledgeID)
		require.Empty(t, row.LastError, row.KnowledgeID)
	}
	require.Equal(t, "failed", all.Documents[1].WikiStatus)
	require.True(t, all.Documents[1].CanRetry)
	require.Equal(t, "partial", all.Documents[2].WikiStatus)
	require.Equal(t, "completed", all.Documents[8].WikiStatus)
	pending := all.Documents[6]
	require.Equal(t, "pending", pending.WikiStatus)
	require.Equal(t, 3, pending.PagesTotal)
	require.Equal(t, 2, pending.PagesDone)
	require.Equal(t, 3, pending.PageRetries)
	require.Empty(t, pending.LastError)
	encoded, err := json.Marshal(all)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "private recovery snapshot")
	for _, status := range []string{"failed", "partial", "not_started", "pending", "completed", ""} {
		want := make([]string, 0)
		for _, row := range all.Documents {
			if status == "" || row.WikiStatus == status {
				want = append(want, row.KnowledgeID)
			}
		}
		got := make([]string, 0)
		for page := 1; page <= len(want)+1; page++ {
			result, err := progress.WikiDocuments(ctx, kb, status, page, 1)
			require.NoError(t, err)
			require.EqualValues(t, len(want), result.Total, status)
			require.EqualValues(t, 2, result.FailedTotal, status)
			for _, row := range result.Documents {
				got = append(got, row.KnowledgeID)
			}
		}
		require.Equal(t, want, got, status)
	}
	missing, err := progress.WikiDocuments(ctx, "k074-missing", "", 1, 10)
	require.NoError(t, err)
	require.Zero(t, missing.Total)
	require.Empty(t, missing.Documents)
}

func TestWikiDocumentsBatchedRevisions(t *testing.T) {
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "wiki.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	const kb = "k074-batch"
	require.NoError(t, db.Exec("INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES(?,?,'','')", kb, kb).Error)
	const count = wikiDocumentsBatchSize + 1
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("k074-batch-%04d", i)
		require.NoError(t, db.Exec(`INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status) VALUES(?,?,'manual',?,'manual','completed')`, id, kb, id).Error)
		var doc types.Knowledge
		require.NoError(t, db.Where("id=?", id).Take(&doc).Error)
		revision, err := documentRevision(db, &doc)
		require.NoError(t, err)
		require.NoError(t, db.Create(&types.WikiIngestResult{KnowledgeBaseID: kb, KnowledgeID: id, SourceRevision: revision, WikiStatus: "failed", UpdatedAt: time.Now().UTC()}).Error)
	}
	chunkReads := 0
	require.NoError(t, db.Callback().Query().After("gorm:query").Register("test:k074-revision-batch", func(tx *gorm.DB) {
		if strings.Contains(tx.Statement.SQL.String(), "chunks.content_revision") {
			chunkReads++
		}
	}))
	defer db.Callback().Query().Remove("test:k074-revision-batch")
	result, err := NewDocumentProgressService(db, nil).WikiDocuments(t.Context(), kb, "failed", 4, 100)
	require.NoError(t, err)
	require.EqualValues(t, count, result.Total)
	require.EqualValues(t, count, result.FailedTotal)
	require.Len(t, result.Documents, 1)
	require.Equal(t, "k074-batch-0300", result.Documents[0].KnowledgeID)
	require.Equal(t, 2, chunkReads)
}

func TestWikiDurableDocumentLifecycle(t *testing.T) {
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "wiki.db"), false, true, &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer closeDB()
	ctx := context.Background()
	if err := db.Exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id,indexing_strategy) VALUES('k','test','e','s','{"wiki_enabled":true}');
 INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status,pending_subtasks_count) VALUES('d','k','file','title','file','finalizing',1);
 INSERT INTO chunks(id,knowledge_base_id,knowledge_id,chunk_type,content,chunk_index,start_at,end_at,seq_id,is_enabled) VALUES('c','k','d','text','hello',0,0,5,1,true);`).Error; err != nil {
		t.Fatal(err)
	}
	pending := repository.NewTaskPendingOpsRepository(db)
	if err := pending.Enqueue(ctx, &types.TaskPendingOp{TaskType: wikiTaskType, Scope: wikiTaskScope, ScopeID: "k", DedupKey: "d", Op: WikiOpIngest, Payload: []byte(`{"op":"ingest","knowledge_id":"d"}`)}); err != nil {
		t.Fatal(err)
	}
	svc := &wikiIngestService{pendingRepo: pending}
	progress := NewDocumentProgressService(db, nil)
	list := func(status string) {
		t.Helper()
		docs, err := progress.WikiDocuments(ctx, "k", status, 1, 20)
		if err != nil || docs.Total != 1 || len(docs.Documents) != 1 || docs.Documents[0].WikiStatus != status {
			t.Fatalf("want %s: %+v %v", status, docs, err)
		}
	}
	claim := func() (*wikiRun, *wikiWork) {
		t.Helper()
		rows, err := pending.ClaimBatch(ctx, wikiTaskType, wikiTaskScope, "k", 1, time.Now().UTC().Add(-time.Hour))
		if err != nil || len(rows) != 1 {
			t.Fatalf("claim: %v %v", rows, err)
		}
		ops, _ := svc.decodePendingRows(ctx, rows)
		run := newWikiRun(svc, ops)
		w := run.docs["d"]
		if err := w.prepare(ctx, "k", "zh"); err != nil {
			t.Fatal(err)
		}
		return run, w
	}
	list("pending")
	run, w := claim()
	list("running")
	updates := []SlugUpdate{{Slug: "entity/test", KnowledgeID: "d", Type: "entity"}}
	if err := w.save(ctx, wikiMapped{Doc: &docIngestResult{KnowledgeID: "d", DocTitle: "doc"}, Updates: updates}); err != nil {
		t.Fatal(err)
	}
	pageCtx, active, err := run.page(ctx, "entity/test", updates)
	if err != nil || len(active) != 1 {
		t.Fatal(active, err)
	}
	page := &types.WikiPage{ID: "p", KnowledgeBaseID: "k", Slug: "entity/test", Version: 1, Status: types.WikiPageStatusDraft, Title: "HELLO", Content: "中文", SourceRefs: types.StringArray{"d|doc"}, Aliases: types.StringArray{"A_B"}}
	pages := repository.NewWikiPageRepository(db)
	if err := pages.Create(pageCtx, page); err != nil {
		t.Fatal(err)
	}
	if err := run.release(ctx); err != nil {
		t.Fatal(err)
	}
	run, w = claim()
	_, active, err = run.page(ctx, "entity/test", updates)
	if err != nil || len(active) != 0 {
		t.Fatal("repeated page", active, err)
	}
	if err := w.settle(ctx, "k", false); err != nil {
		t.Fatal(err)
	}
	list("completed")
	result, total, err := pages.List(ctx, &types.WikiPageListRequest{KnowledgeBaseID: "k", Query: "ell 中文 a_b", SourceRef: "d", Page: 1, PageSize: 10})
	if err != nil || total != 1 || result[0].Status != types.WikiPageStatusPublished {
		t.Fatal(result, total, err)
	}
	for _, q := range []string{"a%b", "[", ","} {
		_, total, err = pages.List(ctx, &types.WikiPageListRequest{KnowledgeBaseID: "k", Query: q, Page: 1, PageSize: 10})
		if err != nil || total != 0 {
			t.Fatal(q, total, err)
		}
	}

	// A paused plan is recoverable, but replaying an old revision is refused.
	if err := pending.Enqueue(ctx, &types.TaskPendingOp{TaskType: wikiTaskType, Scope: wikiTaskScope, ScopeID: "k", DedupKey: "d", Op: WikiOpIngest, Payload: []byte(`{"op":"ingest","knowledge_id":"d"}`)}); err != nil {
		t.Fatal(err)
	}
	run, w = claim()
	if err := w.save(ctx, wikiMapped{Doc: &docIngestResult{KnowledgeID: "d"}, Updates: updates}); err != nil {
		t.Fatal(err)
	}
	if err := run.release(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pending.(interfaces.TaskPendingOpsDrainer).DrainUnclaimedAndRelease(ctx, wikiTaskType, wikiTaskScope, "k", WikiOpIngest, time.Now().UTC().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	list("failed")
	require.NoError(t, db.Create(&types.WikiIngestResult{KnowledgeBaseID: "k", KnowledgeID: "d", SourceAttempt: w.plan.SourceAttempt, SourceRevision: "late-old", WikiStatus: "completed", UpdatedAt: time.Now().UTC().Add(time.Hour)}).Error)
	list("failed")
	require.NoError(t, db.Exec("UPDATE chunks SET content=? WHERE id='c'", " \t\r\n\u3000").Error)
	require.ErrorContains(t, db.Transaction(func(tx *gorm.DB) error { return restoreWikiDocument(tx, "k", "d") }), "no non-empty ready body chunks")
	require.NoError(t, db.Exec("UPDATE chunks SET content='hello' WHERE id='c'").Error)
	if err := db.Transaction(func(tx *gorm.DB) error { return restoreWikiDocument(tx, "k", "d") }); err != nil {
		t.Fatal(err)
	}
	list("pending")
	run, w = claim()
	if !w.op.ManualRetry || w.mapped.Doc == nil || w.plan.Payload == "" {
		t.Fatal("missing restored plan")
	}
	if err := run.release(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pending.(interfaces.TaskPendingOpsDrainer).DrainUnclaimedAndRelease(ctx, wikiTaskType, wikiTaskScope, "k", WikiOpIngest, time.Now().UTC().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE chunks SET content_revision=1 WHERE id='c'").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return restoreWikiDocument(tx, "k", "d") }); err == nil {
		t.Fatal("stale revision restored")
	}
	_, err = pages.GetByID(ctx, "p")
	require.ErrorIs(t, err, repository.ErrWikiPageNotFound)
	// Start the independent contribution / revision checks on a fresh page.
	page = &types.WikiPage{ID: "fresh", KnowledgeBaseID: "k", Slug: "entity/fresh", Version: 1, Status: types.WikiPageStatusPublished, Title: "HELLO", Content: "中文", SourceRefs: types.StringArray{"d|doc"}}
	require.NoError(t, pages.Create(ctx, page))
	page, err = pages.GetByID(ctx, "fresh")
	require.NoError(t, err)
	writeCtx := repository.WithWikiContributions(types.WithWikiPageWriteSnapshot(ctx, page), []types.WikiPageContribution{{KnowledgeID: "d", Content: "fact"}})
	if err := pages.UpdateMeta(writeCtx, page); err != nil {
		t.Fatal(err)
	}
	wikiService := &wikiPageService{repo: pages}
	read, err := wikiService.GetPageBySlug(ctx, "k", page.Slug)
	if err != nil || len(read.Contributions) != 1 || read.Content != "中文" {
		t.Fatalf("contribution: %+v %v", read, err)
	}
	if err := pages.UpdateMeta(writeCtx, page); err == nil {
		t.Fatal("stale contribution write")
	}
	prior := read.Version
	read.Content = "更新后的正文"
	changed, err := wikiService.UpdatePage(ctx, read)
	require.NoError(t, err)
	withdraw := repository.WithWikiContributions(types.WithWikiPageWriteSnapshot(ctx, changed), []types.WikiPageContribution{{KnowledgeID: "d"}})
	changed.SourceRefs = nil
	changed.ChunkRefs = types.StringArray{"legacy"}
	require.NoError(t, pages.UpdateMeta(withdraw, changed))
	_, err = wikiService.RevertPageToVersion(ctx, "k", page.Slug, prior)
	require.NoError(t, err)
	reverted, err := wikiService.GetPageBySlug(ctx, "k", page.Slug)
	require.NoError(t, err)
	require.Equal(t, "中文", reverted.Content)
	require.Equal(t, prior+2, reverted.Version)
	require.Empty(t, reverted.SourceRefs)
	require.Empty(t, reverted.Contributions)
	require.Equal(t, types.StringArray{"legacy"}, reverted.ChunkRefs)
	var remaining int64
	require.NoError(t, db.Model(&types.WikiPageContribution{}).Where("page_id = ?", page.ID).Count(&remaining).Error)
	require.Zero(t, remaining)
	restore := repository.WithWikiContributions(types.WithWikiPageWriteSnapshot(ctx, reverted), []types.WikiPageContribution{{KnowledgeID: "d", Content: "新说明"}})
	reverted.SourceRefs = types.StringArray{"d|doc"}
	require.NoError(t, pages.UpdateMeta(restore, reverted))
	if err := pages.DeleteByID(ctx, page.ID); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&types.WikiPageContribution{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("leaked contributions: %d %v", count, err)
	}
}
