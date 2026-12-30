package handler

import (
	"github.com/gin-gonic/gin"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"strings"
)

// @Summary 查看已确认的文档实体映射
// @Tags 检索
// @Param id path string true "知识库 ID"
// @Success 200 {object} handler.DataResponse{data=[]types.EntityMapping}
// @Security Bearer
// @Router /knowledge-bases/{id}/graph/entities/mappings [get]
func (h *KnowledgeBaseHandler) EntityMappings(c *gin.Context) {
	var m types.EntityMapping
	limitJSONBody(c, 8192)
	if c.Request.Method == "POST" && c.ShouldBindJSON(&m) != nil {
		_ = c.Error(apperrors.NewBadRequestError("invalid entity mapping"))
		return
	}
	rows, err := h.service.EntityMappings(c.Request.Context(), c.Param("id"), c.FullPath()[strings.LastIndex(c.FullPath(), "/")+1:], m)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(200, gin.H{"success": true, "data": rows})
}

// @Summary 确认或拆分跨文档实体映射
// @Tags 检索
// @Accept json
// @Param id path string true "知识库 ID"
// @Param request body types.EntityMapping true "确认传两端文档及名称，拆分传映射 ID"
// @Success 200 {object} handler.DataResponse{data=[]types.EntityMapping}
// @Security Bearer
// @Router /knowledge-bases/{id}/graph/entities/confirm [post]
// @Router /knowledge-bases/{id}/graph/entities/split [post]
func (h *KnowledgeBaseHandler) ChangeEntityMapping(c *gin.Context) { h.EntityMappings(c) }
