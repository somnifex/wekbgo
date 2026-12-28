package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type orphanQueue struct {
	interfaces.TaskInspector
	interfaces.RuntimeTaskInspector
	task                               types.RuntimeTaskInfo
	replaceAt, reads, deletes, cancels int
	readBack                           error
}

func (q *orphanQueue) GetRuntimeTask(context.Context, string, string) (*types.RuntimeTaskInfo, bool, error) {
	q.reads++
	if q.reads == q.replaceAt {
		q.task.Attempt++
	}
	if q.reads == 4 && q.readBack != nil {
		return nil, true, q.readBack
	}
	task := q.task
	return &task, true, nil
}

func (q *orphanQueue) CancelKnowledgeParse(context.Context, string) (*types.Knowledge, error) {
	q.cancels++
	return nil, repository.ErrKnowledgeNotFound
}

func (q *orphanQueue) ForceDeleteRuntimeTask(context.Context, string, string) (bool, error) {
	q.deletes++
	return true, context.DeadlineExceeded
}

func TestRuntimeCancelOrphan(t *testing.T) {
	for _, tc := range []struct {
		name                            string
		replaceAt                       int
		readBack                        error
		status, reads, cancels, deletes int
	}{
		{"replaced before cancel", 2, nil, 409, 2, 0, 0},
		{"replaced before cleanup", 3, nil, 409, 3, 1, 0},
		{"replaced after timeout", 4, nil, 409, 4, 1, 1},
		{"read timed out", 0, context.DeadlineExceeded, 409, 4, 1, 1},
		{"confirmed gone", 0, asynq.ErrTaskNotFound, 200, 4, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			queue := types.QueueDefinitions()[0].Name
			q := &orphanQueue{replaceAt: tc.replaceAt, readBack: tc.readBack, task: types.RuntimeTaskInfo{ID: "task", Queue: queue, Type: types.TypeDocumentProcess, KnowledgeID: "doc", KnowledgeBaseID: "kb", Attempt: 1, State: types.RuntimeTaskRetry, AllowedActions: []types.RuntimeTaskAction{types.RuntimeTaskActionCancel}}}
			h := SystemHandler{taskInspector: q, knowledgeSvc: q}
			r := gin.New()
			r.POST("/queues/:queue/tasks/:task_id/actions/:action", h.MutateRuntimeTask)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/queues/"+queue+"/tasks/task/actions/cancel", nil))
			require.Equal(t, tc.status, w.Code)
			require.Equal(t, tc.reads, q.reads)
			require.Equal(t, tc.cancels, q.cancels)
			require.Equal(t, tc.deletes, q.deletes)
		})
	}
}
