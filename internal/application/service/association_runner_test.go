package service

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type associationQueue chan *asynq.Task

func (q associationQueue) Enqueue(task *asynq.Task, _ ...asynq.Option) (*asynq.TaskInfo, error) {
	q <- task
	return nil, errors.New("queue unavailable")
}

func TestAssociationLeaseAndRecovery(t *testing.T) {
	db := associationDB(t)
	queue := make(associationQueue, 16)
	svc := &knowledgeBaseService{db: db, asynqClient: queue}
	run := types.AssociationRun{ID: "build", KB: "kb", Creator: "owner", Mode: "full", Targets: "wiki", State: "pending"}
	require.NoError(t, db.Create(&run).Error)
	ctx := t.Context()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { svc.DispatchAssociations(ctx) })
	}
	wg.Wait()
	require.Len(t, queue, 1)
	old := <-queue
	var job associationJob
	require.NoError(t, json.Unmarshal(old.Payload(), &job))
	require.EqualValues(t, 1, job.Epoch)
	var current types.AssociationRun
	read := func() { t.Helper(); require.NoError(t, db.Where("id=?", run.ID).Take(&current).Error) }
	read()
	require.Greater(t, current.Lease, time.Now().Unix())
	require.LessOrEqual(t, current.Lease, time.Now().Unix()+10)
	require.NoError(t, db.Model(&run).Updates(map[string]any{"state": "running", "lease": 1}).Error)
	svc.DispatchAssociations(ctx)
	require.Len(t, queue, 1)
	next := <-queue
	require.NoError(t, svc.ProcessAssociationBuild(ctx, old))
	read()
	require.EqualValues(t, 2, current.Epoch)
	require.Equal(t, "pending", current.State)
	require.NoError(t, db.Model(&run).Update("state", "running").Error)
	run.Epoch = job.Epoch
	worker := associationWorker{service: svc, run: run, ctx: ctx}
	require.ErrorIs(t, worker.commit(func(*gorm.DB) error { t.Fatal("stale worker published"); return nil }), errAssociationLost)
	require.NoError(t, svc.ProcessAssociationBuild(ctx, next))
	read()
	require.Equal(t, "running", current.State)
	require.NoError(t, db.Model(&run).Updates(map[string]any{"state": "canceling", "lease": 1}).Error)
	svc.DispatchAssociations(ctx)
	require.NoError(t, svc.ProcessAssociationBuild(ctx, next))
	read()
	require.Equal(t, "canceled", current.State)
	require.Empty(t, queue)
}

func TestAssociationSnapshotScaleAndInvalidation(t *testing.T) {
	db := associationDB(t)
	require.NoError(t, db.Exec("WITH RECURSIVE ids(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM ids WHERE i<1000) INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status,enable_status) SELECT 'file'||i,'kb','manual','test','manual','completed','enabled' FROM ids").Error)
	var count int64
	require.NoError(t, db.Model(&types.AssociationRun{}).Count(&count).Error)
	require.Zero(t, count)
	kb := &types.KnowledgeBase{ID: "kb"}
	r := types.AssociationRun{ID: "snapshot", KB: "kb", State: "running", Mode: "incremental", Targets: "wiki"}
	require.NoError(t, db.Table("association_states").Where("kb='kb'").Pluck("sequence_no", &r.Snapshot).Error)
	require.NoError(t, db.Create(&r).Error)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		return freezeAssociations(tx, kb, &r, types.AssociationRequest{Targets: []string{"wiki"}})
	}))
	require.Equal(t, 1000, r.Total)
	var first types.AssociationRunItem
	require.NoError(t, db.Where("object_id='file1'").Take(&first).Error)
	worker := associationWorker{service: &knowledgeBaseService{db: db}, run: r, kb: kb, ctx: t.Context()}
	require.NoError(t, worker.checkDocument(db, first))
	require.NoError(t, db.Exec("UPDATE knowledges SET parse_status='processing' WHERE id='file1'").Error)
	require.ErrorIs(t, worker.checkDocument(db, first), errAssociationConflict)
	require.NoError(t, db.Exec("UPDATE knowledges SET parse_status='completed' WHERE id='file1'").Error)
	require.ErrorIs(t, worker.checkDocument(db, first), errAssociationConflict)
}
