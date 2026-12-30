package handler

import (
	"github.com/gin-gonic/gin"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
)

// @Summary 统一检索文档、Wiki 与关系路径
// @Tags 检索
// @Accept json
// @Produce json
// @Param request body types.UnifiedQuery true "检索范围与策略"
// @Success 200 {object} handler.DataResponse{data=types.UnifiedResult}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["retrieve"]}
// @Router /retrieval/search [post]
func (h *KnowledgeBaseHandler) UnifiedSearch(c *gin.Context) { h.executeRetrieval(c, false) }

// @Summary 按知识库检索多跳路径
// @Tags 检索
// @Accept json
// @Produce json
// @Param id path string true "知识库 ID"
// @Param request body types.UnifiedQuery true "查询及 graph 配置"
// @Success 200 {object} handler.DataResponse{data=types.UnifiedResult}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["retrieve"]}
// @Router /knowledge-bases/{id}/graph/paths [post]
func (h *KnowledgeBaseHandler) GraphPaths(c *gin.Context) { h.executeRetrieval(c, true) }
func (h *KnowledgeBaseHandler) executeRetrieval(c *gin.Context, paths bool) {
	limitJSONBody(c, hybridSearchJSONMaxBytes)
	var req types.UnifiedQuery
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(apperrors.NewBadRequestError("invalid retrieval request"))
		return
	}
	if paths {
		req.KBs = []string{c.Param("id")}
		req.Mode = "graph"
	}
	res, err := h.service.UnifiedSearch(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(200, gin.H{"success": true, "data": res})
}
