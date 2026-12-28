package repository

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestDrainUnclaimedAndReleaseKeepsAttemptAcrossBatchBoundary(t *testing.T) {
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "queue.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	require.NoError(t, db.Exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id)
VALUES('kb','test','','')`).Error)
	require.NoError(t, db.Exec(`INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status,pending_subtasks_count)
VALUES('doc-a','kb','file','a','file','finalizing',1),('doc-b','kb','file','b','file','finalizing',1),('doc-c','kb','file','c','file','finalizing',1)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO knowledge_processing_spans(knowledge_id,attempt,span_id,name,kind,status)
VALUES('doc-a',2,'span-a','parse','task','completed')`).Error)
	require.NoError(t, db.Exec(`CREATE TABLE wiki_test_control (reset_done INTEGER NOT NULL DEFAULT 0)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO wiki_test_control DEFAULT VALUES`).Error)
	require.NoError(t, db.Exec(`CREATE TRIGGER reset_wiki_generation_once
AFTER UPDATE OF pending_subtasks_count ON knowledges
WHEN OLD.id='doc-b' AND OLD.pending_subtasks_count=1 AND NEW.pending_subtasks_count=0
  AND (SELECT reset_done FROM wiki_test_control)=0
BEGIN
  UPDATE wiki_test_control SET reset_done=1;
  UPDATE knowledges SET pending_subtasks_count=1,parse_status='finalizing' WHERE id=NEW.id;
END`).Error)

	stale := time.Now().Add(time.Minute)
	ops := make([]types.TaskPendingOp, 0, 1000)
	appendOp := func(key string, attempt int) {
		payload, err := json.Marshal(map[string]any{"attempt": attempt})
		require.NoError(t, err)
		ops = append(ops, types.TaskPendingOp{TaskType: "wiki:ingest", Scope: types.TaskScopeKnowledgeBase,
			ScopeID: "kb", Op: "ingest", DedupKey: key, Payload: payload, EnqueuedAt: time.Now().UTC()})
	}
	for range 499 {
		appendOp("doc-a", 2)
	}
	appendOp("doc-b", 1)
	for range 499 {
		appendOp("doc-a", 1)
	}
	appendOp("doc-c", 1)
	require.NoError(t, db.CreateInBatches(&ops, 100).Error)

	released, err := (&taskPendingOpsRepository{db: db}).DrainUnclaimedAndRelease(
		t.Context(), "wiki:ingest", types.TaskScopeKnowledgeBase, "kb", "ingest", stale,
	)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"doc-a", "doc-b", "doc-c"}, released)

	var a, b types.Knowledge
	require.NoError(t, db.Select("parse_status", "pending_subtasks_count").Take(&a, "id=?", "doc-a").Error)
	require.Equal(t, types.ParseStatusCompleted, a.ParseStatus)
	require.Zero(t, a.PendingSubtasksCount)
	require.NoError(t, db.Select("parse_status", "pending_subtasks_count").Take(&b, "id=?", "doc-b").Error)
	require.Equal(t, types.ParseStatusFinalizing, b.ParseStatus)
	require.Equal(t, 1, b.PendingSubtasksCount)
}

func TestDrainUnclaimedManualRetryPlanDoesNotReleaseWikiSlot(t *testing.T) {
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "queue.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	require.NoError(t, db.Exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id)
VALUES('kb','test','','')`).Error)
	require.NoError(t, db.Exec(`INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status,pending_subtasks_count)
VALUES('doc','kb','file','doc','file','finalizing',1)`).Error)

	payload, err := json.Marshal(map[string]any{"attempt": 2, "manual_retry": true})
	require.NoError(t, err)
	job := types.TaskPendingOp{TaskType: "wiki:ingest", Scope: types.TaskScopeKnowledgeBase, ScopeID: "kb",
		DedupKey: "doc", Op: "ingest", Payload: payload, EnqueuedAt: time.Now().UTC()}
	require.NoError(t, db.Create(&job).Error)
	plan := types.WikiIngestPlan{PendingOpID: job.ID, KnowledgeBaseID: "kb", KnowledgeID: "doc",
		SourceAttempt: 2, SourceRevision: "revision", FormatVersion: 1, Payload: "snapshot", UpdatedAt: time.Now().UTC()}
	require.NoError(t, db.Create(&plan).Error)

	released, err := (&taskPendingOpsRepository{db: db}).DrainUnclaimedAndRelease(
		t.Context(), "wiki:ingest", types.TaskScopeKnowledgeBase, "kb", "ingest", time.Now().UTC().Add(time.Minute),
	)
	require.NoError(t, err)
	require.Empty(t, released)

	var doc types.Knowledge
	require.NoError(t, db.Select("parse_status", "pending_subtasks_count").Take(&doc, "id=?", "doc").Error)
	require.Equal(t, types.ParseStatusFinalizing, doc.ParseStatus)
	require.Equal(t, 1, doc.PendingSubtasksCount)
	var remaining int64
	require.NoError(t, db.Model(&types.TaskPendingOp{}).Where("id=?", job.ID).Count(&remaining).Error)
	require.Zero(t, remaining)
}

func TestDrainWikiMixedAttemptsAcrossBatches(t *testing.T) {
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "queue.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	require.NoError(t, db.Exec("INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES('kb','test','','')").Error)
	for _, key := range []string{"payload", "plan", "manual"} {
		require.NoError(t, db.Exec("INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status,pending_subtasks_count) VALUES(?,'kb','file',?,'file','finalizing',1)", key, key).Error)
		require.NoError(t, db.Create(&types.KnowledgeProcessingSpan{KnowledgeID: key, Attempt: 3, SpanID: key, Name: "parse", Status: "done"}).Error)
	}
	var ops []types.TaskPendingOp
	add := func(key string, attempt int, manual bool) {
		raw, err := json.Marshal(map[string]any{"attempt": attempt, "manual_retry": manual})
		require.NoError(t, err)
		ops = append(ops, types.TaskPendingOp{TaskType: "wiki:ingest", Scope: types.TaskScopeKnowledgeBase, ScopeID: "kb",
			Op: "ingest", DedupKey: key, Payload: raw, EnqueuedAt: time.Now().UTC()})
	}
	add("plan", 3, false)
	add("manual", 2, false)
	for len(ops) < 500 {
		add("payload", 2, false)
	}
	add("payload", 3, false)
	add("plan", 0, false)
	add("manual", 3, true)
	require.NoError(t, db.CreateInBatches(&ops, 100).Error)
	for i, attempt := range map[int]int{501: 2, 502: 3} {
		require.NoError(t, db.Create(&types.WikiIngestPlan{PendingOpID: ops[i].ID, KnowledgeBaseID: "kb", KnowledgeID: ops[i].DedupKey,
			SourceAttempt: attempt, SourceRevision: "revision", FormatVersion: 1, Payload: "snapshot", UpdatedAt: time.Now().UTC()}).Error)
	}
	q := &taskPendingOpsRepository{db: db}
	_, err = q.DrainUnclaimedAndRelease(t.Context(), "wiki:ingest", types.TaskScopeKnowledgeBase, "kb", "ingest", time.Now().UTC())
	require.NoError(t, err)
	for key, want := range map[string]int{"payload": 0, "plan": 1, "manual": 1} {
		var count int
		require.NoError(t, db.Raw("SELECT pending_subtasks_count FROM knowledges WHERE id=?", key).Row().Scan(&count))
		require.Equal(t, want, count, key)
	}
}

func TestDeleteUnclaimedOpsChecksClaimEpoch(t *testing.T) {
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "queue.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	row := &types.TaskPendingOp{TaskType: "wiki:ingest", Scope: types.TaskScopeKnowledgeBase, ScopeID: "kb", Op: "retract",
		DedupKey: "doc", Payload: []byte("{}"), EnqueuedAt: time.Now().UTC()}
	require.NoError(t, db.Create(row).Error)
	require.NoError(t, db.Model(&types.TaskPendingOp{}).Where("id=?", row.ID).Update("claim_epoch", row.ClaimEpoch+1).Error)
	q := &taskPendingOpsRepository{db: db}
	for _, want := range []int64{1, 0} {
		require.NoError(t, q.DeleteUnclaimedOps(t.Context(), row.TaskType, row.Scope, row.ScopeID, row.Op, time.Now().UTC(), []*types.TaskPendingOp{row}))
		var count int64
		require.NoError(t, db.Model(&types.TaskPendingOp{}).Where("id=?", row.ID).Count(&count).Error)
		require.Equal(t, want, count)
		row.ClaimEpoch++
	}
}
