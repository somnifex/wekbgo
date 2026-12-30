package handler

import (
	"github.com/gin-gonic/gin"
	"strings"
)

// @Summary 查看检索能力或索引状态
// @Tags 检索
// @Param id path string true "知识库 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/retrieval/capabilities [get]
// @Router /knowledge-bases/{id}/retrieval/indexes [get]
func (h *KnowledgeBaseHandler) RetrievalIndex(c *gin.Context) {
	op := c.FullPath()[strings.LastIndex(c.FullPath(), "/")+1:]
	result, e := h.service.RetrievalIndex(c.Request.Context(), c.Param("id"), op, c.Query("after"))
	if e != nil {
		_ = c.Error(e)
		return
	}
	c.JSON(200, gin.H{"success": true, "data": result})
}

// @Summary 提交 Wiki 检索索引重建任务
// @Tags 检索
// @Param id path string true "知识库 ID"
// @Param Idempotency-Key header string false "幂等键"
// @Success 202 {object} handler.DataResponse
// @Security Bearer
// @Router /knowledge-bases/{id}/retrieval/indexes/rebuild [post]
func (h *KnowledgeBaseHandler) RebuildRetrievalIndex(c *gin.Context) {
	h.association(c, "rebuild", 202)
}
