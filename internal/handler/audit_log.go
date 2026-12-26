package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/middleware"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

type AuditLogHandler struct {
	auditService interfaces.AuditLogService
}

// NewAuditLogHandler constructs the handler.
func NewAuditLogHandler(auditService interfaces.AuditLogService) *AuditLogHandler {
	return &AuditLogHandler{auditService: auditService}
}

type auditLogListResponse struct {
	Success bool              `json:"success"`
	Data    []*types.AuditLog `json:"data"`
	// NextCursor is the id of the last entry on this page, 0 when it is empty.
	NextCursor uint64 `json:"next_cursor" extensions:"x-agent"`
}

// @Summary 查询知识库活动记录
// @Tags 审计日志
// @Produce json
// @Param id path string true "知识库 ID"
// @Param after_id query int false "上页末条记录的 ID，返回更早的活动"
// @Param limit query int false "每页条数，默认 50，最多 100"
// @Param action query string false "操作标识"
// @Param outcome query string false "操作结果"
// @Param actor query string false "操作用户 ID"
// @Success 200 {object} auditLogListResponse
// @Failure 404 {object} handler.ErrorResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/activity [get]
func (h *AuditLogHandler) ListKnowledgeBaseActivity(c *gin.Context) {
	ctx := c.Request.Context()
	kbID := c.Param("id")
	grant, ok := middleware.KBAccessFromContext(c)
	if !ok || grant == nil || grant.KnowledgeBase == nil || grant.KnowledgeBase.ID != kbID {
		c.Error(errors.NewNotFoundError("knowledge base not found"))
		return
	}

	if _, err := access.ResolveKB(ctx, grant.KnowledgeBase, types.KBManage); err != nil {
		c.Error(kbAccessHTTPError(err))
		return
	}
	afterID, limit := parseAuditCursor(c)
	q := &interfaces.AuditLogQuery{
		AfterID:     afterID,
		Limit:       limit,
		Action:      types.AuditAction(c.Query("action")),
		Outcome:     types.AuditOutcome(c.Query("outcome")),
		ActorUserID: c.Query("actor"),
		ScopeType:   "knowledge_base",
		ScopeID:     kbID,
	}
	entries, err := h.auditService.List(ctx, q)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{"knowledge_base_id": kbID})
		c.Error(errors.NewInternalServerError(err.Error()))
		return
	}
	var nextCursor uint64
	if n := len(entries); n > 0 {
		nextCursor = entries[n-1].ID
	}
	c.JSON(http.StatusOK, auditLogListResponse{
		Success: true, Data: entries, NextCursor: nextCursor,
	})
}

func parseAuditCursor(c *gin.Context) (uint64, int) {
	var afterID uint64
	if raw := c.Query("after_id"); raw != "" {
		if v, err := strconv.ParseUint(raw, 10, 64); err == nil {
			afterID = v
		}
	}
	limit := 0
	if raw := c.Query("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			limit = v
		}
	}
	return afterID, limit
}

// ListSystemAuditLog godoc
// @Summary      获取平台审计日志
// @Tags 审计日志
// @Description  返回 system-scope的审计事件，覆盖 system.setting_changed / system.admin_promoted / system.admin_revoked 等 SystemAdmin 操作。按 id 倒序的游标分页。
// @Produce      json
// @Param        after_id  query  int     false  "游标：返回 id 小于此值的记录（默认从最新开始）"
// @Param        limit     query  int     false  "页大小，1-100，默认 50"
// @Param        action    query  string  false  "按 action 精确过滤（如 system.setting_changed）"
// @Param        outcome   query  string  false  "按 outcome 精确过滤（success / denied）"
// @Param        actor     query  string  false  "按 actor_user_id 精确过滤"
// @Success      200  {object}  auditLogListResponse
// @Failure      500  {object}  handler.ErrorResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["system_audit_read"]}
// @Router       /system/admin/audit-log [get]
func (h *AuditLogHandler) ListSystemAuditLog(c *gin.Context) {
	ctx := c.Request.Context()

	var afterID uint64
	if raw := c.Query("after_id"); raw != "" {
		if v, err := strconv.ParseUint(raw, 10, 64); err == nil {
			afterID = v
		}
	}
	limit := 0
	if raw := c.Query("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			limit = v
		}
	}

	q := &interfaces.AuditLogQuery{
		AfterID:     afterID,
		Limit:       limit,
		Action:      types.AuditAction(c.Query("action")),
		Outcome:     types.AuditOutcome(c.Query("outcome")),
		ActorUserID: c.Query("actor"),
	}

	entries, err := h.auditService.List(ctx, q)
	if err != nil {
		logger.Error(ctx, err)
		c.Error(errors.NewInternalServerError(err.Error()))
		return
	}

	var nextCursor uint64
	if n := len(entries); n > 0 {
		nextCursor = entries[n-1].ID
	}

	c.JSON(http.StatusOK, auditLogListResponse{
		Success:    true,
		Data:       entries,
		NextCursor: nextCursor,
	})
}
