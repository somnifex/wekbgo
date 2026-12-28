package repository

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestPersistWikiResultAppliedPages(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "wiki.db"), false, true, &gorm.Config{})
		require.NoError(t, err)
		defer closeDB()
		checkPersistWikiResultAppliedPages(t, db)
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
		checkPersistWikiResultAppliedPages(t, tx)
	})
}

func checkPersistWikiResultAppliedPages(t *testing.T, db *gorm.DB) {
	t.Helper()
	const kb, id = "k074-result", "k074-result-doc"
	require.NoError(t, db.Exec("INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES(?,?,'','')", kb, kb).Error)
	require.NoError(t, db.Exec(`INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status) VALUES(?,?,'manual',?,'manual','completed')`, id, kb, id).Error)
	job := types.TaskPendingOp{TaskType: "wiki:ingest", Scope: "knowledge_base", ScopeID: kb, DedupKey: id, Op: "ingest", Payload: json.RawMessage(`{}`), EnqueuedAt: time.Now().UTC()}
	require.NoError(t, db.Create(&job).Error)
	plan := types.WikiIngestPlan{PendingOpID: job.ID, KnowledgeBaseID: kb, KnowledgeID: id, SourceAttempt: 1, SourceRevision: "revision", FormatVersion: 1, Attempts: 2, Language: "en", Payload: "mapped input", ModelCalls: 4, ReportedCalls: 3, Tokens: 100, UpdatedAt: time.Now().UTC()}
	require.NoError(t, db.Create(&plan).Error)
	pages := []types.WikiPageProgress{
		{PendingOpID: job.ID, Slug: "applied", Applied: true, Attempts: 2},
		{PendingOpID: job.ID, Slug: "handed", Applied: true, EffectsDone: true, HandedOff: true, Attempts: 3},
		{PendingOpID: job.ID, Slug: "waiting", Attempts: 1},
	}
	require.NoError(t, db.Create(&pages).Error)
	require.NoError(t, PersistWikiResult(db, plan, "failed", "generation_failed", 3))
	read := func() types.WikiIngestResult {
		t.Helper()
		var result types.WikiIngestResult
		require.NoError(t, db.Where("knowledge_base_id=? AND knowledge_id=?", kb, id).Take(&result).Error)
		return result
	}
	result := read()
	require.Equal(t, "partial", result.WikiStatus)
	require.Equal(t, 2, result.PagesDone)
	require.Equal(t, 3, result.PagesTotal)
	require.Equal(t, 3, result.PageRetries)
	require.Equal(t, plan.ModelCalls, result.ModelCalls)
	require.Equal(t, plan.ReportedCalls, result.ReportedCalls)
	require.Equal(t, plan.Tokens, result.Tokens)
	var snapshot types.WikiRecoverySnapshot
	require.NoError(t, json.Unmarshal([]byte(result.Snapshot), &snapshot))
	require.Equal(t, plan.Language, snapshot.Plan.Language)
	require.Len(t, snapshot.Pages, 3)
	require.True(t, snapshot.Pages[0].Applied)
	require.False(t, snapshot.Pages[0].HandedOff)
	// Applying every page is still insufficient to declare completion.
	require.NoError(t, db.Model(&types.WikiPageProgress{}).Where("pending_op_id=?", job.ID).Update("applied", true).Error)
	err := PersistWikiResult(db, plan, "completed", "", 0)
	require.ErrorContains(t, err, "incomplete page receipts")
	require.Equal(t, result, read())
	require.NoError(t, db.Model(&types.WikiPageProgress{}).Where("pending_op_id=?", job.ID).Updates(map[string]any{"effects_done": true, "handed_off": true}).Error)
	require.NoError(t, PersistWikiResult(db, plan, "completed", "", 0))
	completed := read()
	require.Equal(t, "completed", completed.WikiStatus)
	require.Equal(t, 3, completed.PagesDone)
	require.Equal(t, 3, completed.PagesTotal)
	require.Empty(t, completed.Snapshot)
	require.Empty(t, completed.LastError)
}

func TestWikiSnapshotRecreation(t *testing.T) {
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "wiki.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	r := &wikiPageRepository{db: db}
	ctx := t.Context()
	require.NoError(t, db.Exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES('kb','test','','')`).Error)
	require.NoError(t, db.Exec(`INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status,enable_status) VALUES('a','kb','file','a','file','completed','enabled'),('b','kb','file','b','file','completed','enabled')`).Error)
	create := func(id string) *types.WikiPage {
		t.Helper()
		require.NoError(t, db.Exec(`INSERT INTO wiki_pages(id,knowledge_base_id,slug,source_refs) VALUES(?,'kb','concept/tide','["a","b"]')`, id).Error)
		var p types.WikiPage
		require.NoError(t, db.Take(&p, "id=?", id).Error)
		require.NoError(t, applyWikiContributions(db, &p, []types.WikiPageContribution{{KnowledgeID: "a", Content: "first"}, {KnowledgeID: "b", Content: "second"}}))
		return &p
	}
	old := create("old")
	require.NoError(t, r.DeleteWikiSnapshot(ctx, old))
	current := create("new")
	require.ErrorIs(t, r.DeleteWikiSnapshot(ctx, old), ErrWikiPageNotFound)
	require.NoError(t, r.LoadContributions(ctx, current))
	require.Len(t, current.Contributions, 2)
	require.NoError(t, db.Delete(&types.Knowledge{}, "id=?", "a").Error)
	for range 2 {
		require.NoError(t, applyWikiContributions(db, current, []types.WikiPageContribution{{KnowledgeID: "a"}}))
		require.NoError(t, r.LoadContributions(ctx, current))
		require.Len(t, current.Contributions, 1)
		require.Equal(t, "second", current.Contributions[0].Content)
	}
	current.SourceRefs = nil
	require.NoError(t, r.LoadContributions(ctx, current))
	require.Empty(t, current.Contributions)
}
