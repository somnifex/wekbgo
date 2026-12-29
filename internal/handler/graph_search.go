package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

// GraphSearchHandler exposes a read-only JSON view of one authorized KB graph.
type GraphSearchHandler struct {
	kbHandler *KnowledgeBaseHandler
	service   interfaces.GraphSearchService
}

// NewGraphSearchHandler reuses the standard KB access resolver.
func NewGraphSearchHandler(kbHandler *KnowledgeBaseHandler, service interfaces.GraphSearchService) *GraphSearchHandler {
	return &GraphSearchHandler{kbHandler: kbHandler, service: service}
}

// Search godoc
// @Summary      查询知识图谱
// @Tags 检索
// @Description  对单个授权知识库按实体名进行区分大小写的子串查询，返回实体、定向关系及仍然有效的来源分块。不调用模型，不影响默认检索。0 表示使用默认上限。
// @Accept       json
// @Produce      json
// @Param        id       path string                   true "知识库ID"
// @Param        request  body types.GraphSearchRequest true "查询及结果上限"
// @Success      200 {object} handler.DataResponse{data=types.GraphSearchResult}
// @Failure      400 {object} handler.ErrorResponse "参数错误"
// @Failure      401 {object} handler.ErrorResponse "未登录"
// @Failure      403 {object} handler.ErrorResponse "无权访问知识库"
// @Failure      404 {object} handler.ErrorResponse "知识库不存在"
// @Failure      409 {object} handler.ErrorResponse "知识图谱未启用"
// @Failure      500 {object} handler.ErrorResponse "来源校验失败"
// @Failure      503 {object} handler.ErrorResponse "图谱服务不可用"
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["retrieve"]}
// @Router       /knowledge-bases/{id}/graph/search [post]
// @DeprecatedRouter /knowledge-bases/{id}/graph-search [post]
func (h *GraphSearchHandler) Search(c *gin.Context) {
	kb, _, _, err := h.kbHandler.validateAndGetKnowledgeBase(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	var req types.GraphSearchRequest
	if err := decoder.Decode(&req); err != nil {
		_ = c.Error(apperrors.NewBadRequestError("Invalid graph query request"))
		return
	}
	// Reject trailing JSON rather than silently executing only the first query.
	if err := decoder.Decode(new(any)); err != io.EOF {
		_ = c.Error(apperrors.NewBadRequestError("Expected one graph query object"))
		return
	}
	if err := req.Normalize(); err != nil {
		_ = c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	result, err := h.service.Search(c.Request.Context(), kb, req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}

// Overview godoc
// @Summary      获取实体关系图谱概览
// @Tags 检索
// @Description 返回经过来源校验的局部图谱，优先保留完整关系。结果不代表全库统计。
// @Produce      json
// @Param        id       path string                   true "知识库ID"
// @Success      200 {object} handler.DataResponse{data=types.GraphSearchResult}
// @Failure      401 {object} handler.ErrorResponse "未登录"
// @Failure      403 {object} handler.ErrorResponse "无权访问知识库"
// @Failure      404 {object} handler.ErrorResponse "知识库不存在"
// @Failure      409 {object} handler.ErrorResponse "知识图谱未启用"
// @Failure      500 {object} handler.ErrorResponse "来源校验失败"
// @Failure      503 {object} handler.ErrorResponse "图谱服务不可用"
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["retrieve"]}
// @Router       /knowledge-bases/{id}/graph/overview [get]
func (h *GraphSearchHandler) Overview(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	kb, _, _, err := h.kbHandler.validateAndGetKnowledgeBase(c)
	if err != nil {
		_ = c.Error(err)
		return
	}
	result, err := h.service.Overview(c.Request.Context(), kb)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result})
}
