package service

import (
	"encoding/json"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestAssociationMigrationOwnership(t *testing.T) {
	db := associationDB(t)
	seed := func(doc string, pending, attempt int, manual bool) {
		t.Helper()
		require.NoError(t, db.Exec("INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status,pending_subtasks_count) VALUES(?,'kb','file','title','file','finalizing',?)", doc, pending).Error)
		require.NoError(t, db.Exec("INSERT INTO knowledge_processing_spans(knowledge_id,attempt,span_id,name,kind,status) VALUES(?,2,?,'parse','stage','done')", doc, doc).Error)
		payload, err := json.Marshal(WikiPendingOp{Op: WikiOpIngest, KnowledgeID: doc, Attempt: attempt, ManualRetry: manual})
		require.NoError(t, err)
		require.NoError(t, db.Exec("INSERT INTO task_pending_ops(task_type,scope,scope_id,op,dedup_key,payload) VALUES(?,?,'kb','ingest',?,?)", types.TypeWikiIngest, types.TaskScopeKnowledgeBase, doc, payload).Error)
	}
	seed("current", 1, 2, false)
	seed("manual", 1, 2, true)
	seed("old", 1, 1, false)
	seed("unknown", 2, 2, false)
	seed("plan", 1, 99, false)
	require.NoError(t, db.Exec("INSERT INTO wiki_ingest_plans(pending_op_id,knowledge_base_id,knowledge_id,source_attempt,source_revision,updated_at) SELECT id,'kb','plan',2,'rev',CURRENT_TIMESTAMP FROM task_pending_ops WHERE dedup_key='plan'").Error)
	for range 2 {
		require.NoError(t, MigrateAssociationQueue(db))
	}
	for doc, want := range map[string]string{"current": "released", "manual": "manual_retry", "old": "superseded", "unknown": "blocked", "plan": "released"} {
		var result struct {
			Disposition string
			Pending     int
		}
		require.NoError(t, db.Raw("SELECT a.disposition,k.pending_subtasks_count AS pending FROM association_legacy_ops a JOIN knowledges k ON k.id=a.doc WHERE a.doc=?", doc).Scan(&result).Error)
		require.Equal(t, want, result.Disposition, doc)
		require.Equal(t, map[string]int{"unknown": 2, "manual": 1, "old": 1}[doc], result.Pending, doc)
	}
	var n int64
	require.NoError(t, db.Table("task_pending_ops").Where("task_type=?", types.TypeWikiIngest).Count(&n).Error)
	require.Zero(t, n)
}
