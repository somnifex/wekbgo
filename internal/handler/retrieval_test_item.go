package handler

import (
	"github.com/gin-gonic/gin"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"strings"
)

// @Summary 运行单题检索评测
// @Tags 检索
// @Accept json
// @Produce json
// @Param id path string true "知识库 ID"
// @Param request body types.RetrievalTest true "标注及检索策略"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/test [post]
func (h *KnowledgeBaseHandler) EvaluateItem(c *gin.Context) {
	limitJSONBody(c, hybridSearchJSONMaxBytes)
	var item types.RetrievalTest
	invalid := apperrors.NewBadRequestError("invalid test item")
	if c.ShouldBindJSON(&item) != nil || item.Ranked(&types.UnifiedResult{}) == nil || item.NoAnswer != (len(item.Expected) == 0) || len(item.Expected) > 100 {
		_ = c.Error(invalid)
		return
	}
	for _, v := range item.Expected {
		if strings.TrimSpace(v) == "" {
			_ = c.Error(invalid)
			return
		}
	}
	item.Search.KBs = []string{c.Param("id")}
	if item.Search.TopK == 0 {
		item.Search.TopK = 10
	}
	out, err := h.service.UnifiedSearch(c.Request.Context(), item.Search)
	if err != nil {
		_ = c.Error(err)
		return
	}
	ranked := item.Ranked(out)
	metrics := map[int]types.RankingMetrics{}
	for _, k := range []int{1, 3, 5, 10} {
		if k <= item.Search.TopK {
			metrics[k] = types.ScoreRanking(ranked, item.Expected, k)
		}
	}
	c.JSON(200, gin.H{"success": true, "data": gin.H{"retrieval": out, "metrics": metrics}})
}
