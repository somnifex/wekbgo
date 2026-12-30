package handler

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"io"
)

func (h *KnowledgeBaseHandler) association(c *gin.Context, op string, status int) {
	in := types.AssociationRequest{Key: c.GetHeader("Idempotency-Key"), Cursor: c.Query("cursor")}
	if op == "create" || op == "maintenance" {
		d := json.NewDecoder(c.Request.Body)
		d.DisallowUnknownFields()
		if err := d.Decode(&in); err != nil || d.Decode(new(any)) != io.EOF {
			_ = c.Error(apperrors.NewBadRequestError("invalid association request"))
			return
		}
		if op == "maintenance" {
			if (in.Operation != "repair_links" && in.Operation != "repair_structure") || in.Mode != "" || in.Targets != nil {
				_ = c.Error(apperrors.NewBadRequestError("invalid maintenance operation"))
				return
			}
			in.Mode = in.Operation
			in.Targets = []string{"wiki"}
			op = "create"
		} else if in.Operation != "" || (in.Mode != "incremental" && in.Mode != "full" && in.Mode != "index") {
			_ = c.Error(apperrors.NewBadRequestError("invalid build mode"))
			return
		}
	}
	if op == "rebuild" {
		if _, ok := c.GetQuery("after"); ok {
			_ = c.Error(apperrors.NewBadRequestError("Wiki 索引重建已改为后台任务").WithDetails(map[string]string{"reason": "legacy_cursor_unsupported"}))
			return
		}
		if !access.AllowAssociation(c.Request.Context(), c.Param("id"), policy.SearchDiagnostics) {
			_ = c.Error(apperrors.NewForbiddenError("index diagnostics denied"))
			return
		}
		if in.Key == "" {
			in.Key = uuid.NewString()
		}
		op = "create"
		in.Mode = "index"
		in.Targets = []string{"wiki"}
	}
	id := c.Param("run_id")
	if id == "" {
		id = c.Param("candidate_id")
	}
	result, err := h.service.Association(c.Request.Context(), c.Param("id"), op, id, in)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(status, gin.H{"success": true, "data": result})
}

// @Summary 查看跨文件关联状态
// @Tags 跨文件关联
// @Param id path string true "知识库 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/associations/status [get]
func (h *KnowledgeBaseHandler) AssociationStatus(c *gin.Context) { h.association(c, "status", 200) }

// @Summary 查看构建历史
// @Tags 跨文件关联
// @Param id path string true "知识库 ID"
// @Param cursor query string false "分页游标"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/associations/builds [get]
func (h *KnowledgeBaseHandler) AssociationList(c *gin.Context) { h.association(c, "list", 200) }

// @Summary 创建跨文件关联任务
// @Tags 跨文件关联
// @Param id path string true "知识库 ID"
// @Param Idempotency-Key header string true "幂等键"
// @Param request body types.AssociationRequest true "构建请求"
// @Success 202 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/associations/builds [post]
func (h *KnowledgeBaseHandler) AssociationStart(c *gin.Context) { h.association(c, "create", 202) }

// @Summary 查看构建进度
// @Tags 跨文件关联
// @Param id path string true "知识库 ID"
// @Param run_id path string true "任务 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/associations/builds/{run_id} [get]
func (h *KnowledgeBaseHandler) AssociationGet(c *gin.Context) { h.association(c, "get", 200) }

// @Summary 查看构建明细
// @Tags 跨文件关联
// @Param id path string true "知识库 ID"
// @Param run_id path string true "任务 ID"
// @Param cursor query string false "分页游标"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/associations/builds/{run_id}/items [get]
func (h *KnowledgeBaseHandler) AssociationItems(c *gin.Context) { h.association(c, "items", 200) }

// @Summary 取消构建
// @Tags 跨文件关联
// @Param id path string true "知识库 ID"
// @Param run_id path string true "任务 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/associations/builds/{run_id}/cancel [post]
func (h *KnowledgeBaseHandler) AssociationCancel(c *gin.Context) { h.association(c, "cancel", 200) }

// @Summary 重试失败项
// @Tags 跨文件关联
// @Param id path string true "知识库 ID"
// @Param run_id path string true "任务 ID"
// @Param Idempotency-Key header string true "幂等键"
// @Success 202 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/associations/builds/{run_id}/retry [post]
func (h *KnowledgeBaseHandler) AssociationRetry(c *gin.Context) { h.association(c, "retry", 202) }

// @Summary 修复 Wiki
// @Tags 跨文件关联
// @Param id path string true "知识库 ID"
// @Param Idempotency-Key header string true "幂等键"
// @Param request body types.AssociationRequest true "构建请求"
// @Success 202 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/associations/maintenance [post]
func (h *KnowledgeBaseHandler) AssociationMaintenance(c *gin.Context) {
	h.association(c, "maintenance", 202)
}

// @Summary 查看实体候选
// @Tags 跨文件关联
// @Param id path string true "知识库 ID"
// @Param cursor query string false "分页游标"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/associations/entities/candidates [get]
func (h *KnowledgeBaseHandler) AssociationCandidates(c *gin.Context) {
	h.association(c, "candidates", 200)
}

// @Summary 确认实体对应关系
// @Tags 跨文件关联
// @Param id path string true "知识库 ID"
// @Param candidate_id path string true "候选 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/associations/entities/candidates/{candidate_id}/confirm [post]
func (h *KnowledgeBaseHandler) AssociationConfirm(c *gin.Context) { h.association(c, "confirm", 200) }

// @Summary 拒绝实体候选
// @Tags 跨文件关联
// @Param id path string true "知识库 ID"
// @Param candidate_id path string true "候选 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/associations/entities/candidates/{candidate_id}/reject [post]
func (h *KnowledgeBaseHandler) AssociationReject(c *gin.Context) { h.association(c, "reject", 200) }
