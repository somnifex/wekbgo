package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type retryQueueInspector struct {
	interfaces.TaskInspector
	interfaces.RuntimeTaskInspector
	queue string
	err   error
}

func (i *retryQueueInspector) RetryArchivedRuntimeTasks(_ context.Context, queue string) (int, bool, error) {
	i.queue = queue
	return 254, true, i.err
}

type retryQueueAudit struct {
	interfaces.AuditLogService
	entries []*types.AuditLog
}

func (a *retryQueueAudit) Log(_ context.Context, entry *types.AuditLog) error {
	a.entries = append(a.entries, entry)
	return nil
}

func TestRetryArchivedRuntimeTasks(t *testing.T) {
	audit := &retryQueueAudit{}
	h := &SystemHandler{auditSvc: audit}
	retry := func(queue string) *httptest.ResponseRecorder {
		res := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(res)
		c.Request = httptest.NewRequest(http.MethodPost, "/runtime/queues/"+queue+"/archived/retry", nil)
		c.Params = gin.Params{{Key: "queue", Value: queue}}
		h.RetryArchivedRuntimeTasks(c)
		return res
	}
	require.Equal(t, http.StatusServiceUnavailable, retry(types.QueueGraph).Code)
	inspector := &retryQueueInspector{err: errors.New("queue error")}
	h.taskInspector = inspector
	require.Equal(t, http.StatusBadRequest, retry("unknown").Code)
	require.Empty(t, inspector.queue)
	require.Equal(t, http.StatusConflict, retry(types.QueueGraph).Code)
	require.Empty(t, audit.entries)
	inspector.err = nil
	res := retry(types.QueueWiki)
	require.Equal(t, http.StatusOK, res.Code)
	require.JSONEq(t, `{"success":true,"requeued":254}`, res.Body.String())
	require.Equal(t, types.QueueWiki, inspector.queue)
	require.Len(t, audit.entries, 1)
	entry := audit.entries[0]
	require.Equal(t, types.AuditActionSystemQueueArchivedRetried, entry.Action)
	require.Equal(t, types.QueueWiki, entry.TargetID)
	require.JSONEq(t, `{"queue":"wiki","task_id":"","requeued":"254"}`, string(entry.Details))
}
