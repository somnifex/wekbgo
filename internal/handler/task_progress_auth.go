package handler

import (
	"context"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"

	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/utils"
)

// requireTaskProgressTenant ensures async task progress endpoints only
// return data for tasks created under the caller's tenant. Cross-tenant
// probes are hidden as not-found to avoid confirming task existence.
func requireTaskProgressTenant(ctx context.Context, taskID string) error {
	taskTenantID, err := utils.TaskTenantID(taskID)
	if err != nil {
		return apperrors.NewBadRequestError("invalid task ID")
	}
	callerTenantID, ok := types.TenantIDFromContext(ctx)
	if !ok || callerTenantID == 0 {
		return apperrors.NewUnauthorizedError("Unauthorized")
	}
	if taskTenantID != callerTenantID {
		return apperrors.NewNotFoundError("task not found")
	}
	return nil
}

// 进度可能含文件名和处理错误，读取时重新验证关联库。
func requireTaskResources(ctx context.Context, ids ...string) error {
	tenant, _ := types.TenantIDFromContext(ctx)
	for _, id := range ids {
		if id == "" || types.AuthorizeTenantAPIKeyKnowledgeBases(ctx, id) != nil {
			return apperrors.NewNotFoundError("task not found")
		}
		if ok, err := access.CheckPolicy(ctx, id, tenant, policy.TaskView, ""); err != nil || !ok {
			return apperrors.NewNotFoundError("task not found")
		}
	}
	return nil
}
