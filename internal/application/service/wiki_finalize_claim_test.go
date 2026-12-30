package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type wikiDeadlineProbe struct {
	interfaces.KnowledgeBaseService
	deadline time.Time
}

func (p *wikiDeadlineProbe) GetKnowledgeBaseByIDOnly(ctx context.Context, _ string) (*types.KnowledgeBase, error) {
	p.deadline, _ = ctx.Deadline()
	return nil, context.DeadlineExceeded
}

func TestWikiIngestKeepsEarlierDeadline(t *testing.T) {
	t.Setenv("WEKBGO_WIKI_INGEST_TIMEOUT", "2h")
	probe := &wikiDeadlineProbe{}
	svc := &wikiIngestService{kbService: probe}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	task := asynq.NewTask(types.TypeWikiIngest, []byte(`{"knowledge_base_id":"kb"}`))
	require.ErrorIs(t, svc.ProcessWikiIngest(ctx, task), context.DeadlineExceeded)
	require.Equal(t, deadline, probe.deadline)
	require.Equal(t, 150*time.Minute, WikiClaimStaleAfter())
}

// Model the old writer before migration. The current public repository must
// never return an unverified legacy introduction, even after a restart.
type legacyIntroRepository struct {
	interfaces.WikiPageRepository
	db *gorm.DB
}

func (r legacyIntroRepository) GetBySlug(ctx context.Context, kb, slug string) (*types.WikiPage, error) {
	var p types.WikiPage
	err := r.db.WithContext(ctx).Where("knowledge_base_id=? AND slug=?", kb, slug).Take(&p).Error
	return &p, err
}

func TestWikiIntroAfterExit(t *testing.T) {
	ctx := t.Context()
	const kb = "intro"
	db := reopenAfterExit(t, func(db *gorm.DB) {
		require.NoError(t, db.Exec("INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES(?, 'intro','','')", kb).Error)
		pages := legacyIntroRepository{repository.NewWikiPageRepository(db), db}
		require.NoError(t, pages.Create(ctx, &types.WikiPage{ID: "intro-page", KnowledgeBaseID: kb, Slug: "index", Title: "Index", PageType: types.WikiPageTypeIndex, Content: "原简介", Version: 1}))
		queue := repository.NewTaskPendingOpsRepository(db)
		for _, op := range []string{wikiFinalizeOpChange, wikiFinalizeOpSlug} {
			require.NoError(t, queue.Enqueue(ctx, &types.TaskPendingOp{TaskType: wikiFinalizeTaskType, Scope: wikiTaskScope, ScopeID: kb, Op: op, DedupKey: op, Payload: []byte("{}")}))
		}
		rows, err := queue.ClaimBatch(ctx, wikiFinalizeTaskType, wikiTaskScope, kb, 10, time.Now().Add(-time.Hour))
		require.NoError(t, err)
		require.Len(t, rows, 2)
		batch := &wikiFinalizeClaim{rows: rows, store: queue.(wikiStore)}
		for _, row := range rows {
			if row.Op == wikiFinalizeOpChange {
				batch.changes = append(batch.changes, row)
			}
		}
		svc := &wikiIngestService{wikiService: NewWikiPageService(pages, nil, nil, nil)}
		slowCtx, cancel := context.WithTimeout(ctx, time.Minute)
		slow := &wikiScriptedModel{cancel: cancel}
		err = svc.rebuildIndexPage(context.WithValue(slowCtx, wikiFinalizeKey{}, batch), slow, WikiIngestPayload{KnowledgeBaseID: kb}, "新文档", "zh", "")
		cancel()
		require.ErrorIs(t, err, context.Canceled)
		unchanged, err := pages.GetBySlug(ctx, kb, "index")
		require.NoError(t, err)
		require.Equal(t, "原简介", unchanged.Content)
		require.Equal(t, 1, unchanged.Version)
		model := &promptRecorder{id: "intro"}
		write := func() error {
			return svc.rebuildIndexPage(context.WithValue(ctx, wikiFinalizeKey{}, batch), model, WikiIngestPayload{KnowledgeBaseID: kb}, "新文档", "zh", "")
		}
		require.NoError(t, db.Exec("CREATE TRIGGER fail_intro BEFORE UPDATE ON wiki_pages BEGIN SELECT RAISE(ABORT, 'intro failure'); END").Error)
		require.ErrorContains(t, write(), "intro failure")
		require.NoError(t, db.Exec("DROP TRIGGER fail_intro").Error)
		require.NoError(t, write())
		require.Len(t, model.formats, 2)
		// 不运行 finish，直接在简介提交后退出。
	})
	_, err := repository.NewWikiPageRepository(db).GetBySlug(ctx, kb, "index")
	require.ErrorIs(t, err, repository.ErrWikiPageNotFound)
	page, err := (legacyIntroRepository{db: db}).GetBySlug(ctx, kb, "index")
	require.NoError(t, err)
	require.EqualValues(t, 2, page.Version)
	require.Contains(t, page.Content, "潮汐")
	queue := repository.NewTaskPendingOpsRepository(db)
	rows, err := queue.ClaimBatch(ctx, wikiFinalizeTaskType, wikiTaskScope, kb, 10, time.Now().Add(time.Hour))
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, wikiFinalizeOpSlug, rows[0].Op)
}

func TestWikiFinalizeLeaseBudget(t *testing.T) {
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "final.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	queue := repository.NewTaskPendingOpsRepository(db)
	ctx := context.Background()
	require.NoError(t, queue.Enqueue(ctx, &types.TaskPendingOp{TaskType: wikiFinalizeTaskType, Scope: wikiTaskScope, ScopeID: "kb", Op: wikiFinalizeOpChange, Payload: []byte("{}")}))
	claim := func() *wikiFinalizeClaim {
		rows, err := queue.ClaimBatch(ctx, wikiFinalizeTaskType, wikiTaskScope, "kb", 10, time.Now().UTC().Add(-time.Hour))
		require.NoError(t, err)
		require.Len(t, rows, 1)
		return &wikiFinalizeClaim{rows: rows, changes: rows, store: queue.(wikiStore)}
	}
	first := claim()
	require.NoError(t, first.reserve(ctx))
	require.NoError(t, first.release(ctx))
	second := claim()
	require.ErrorIs(t, first.reserve(ctx), repository.ErrClaimLost)
	require.NoError(t, second.reserve(ctx))
	require.NoError(t, second.reserve(ctx))
	require.ErrorIs(t, second.reserve(ctx), errWikiBudget)
	require.NoError(t, second.finish(ctx, nil))
}
