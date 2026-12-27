package handler

import (
	"errors"
	"io"
	"mime"
	"strconv"

	"github.com/gin-gonic/gin"
	app "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
)

func updateResponse(c *gin.Context, data any, e error) {
	if e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			e = app.NewNotFoundError("文档不存在")
		} else if _, ok := app.IsAppError(e); !ok {
			e = app.NewInternalServerError("操作失败")
		}
		c.Error(e)
		return
	}
	c.JSON(200, gin.H{"success": true, "data": data})
}

// ListDocumentUpdates godoc
// @Summary 文档更新列表
// @Description tab=summary 返回 pending 数量，其他视图返回 items 与 total。
// @Tags 知识管理
// @Security Bearer
// @Param id path string true "知识库 ID"
// @Param tab query string false "列表" Enums(pending,tasks,history,summary)
// @Param filter query types.UpdateFilter false "筛选条件"
// @Success 200 {object} handler.DataResponse{data=handler.DocumentUpdatePage}
// @Failure 400 {object} handler.ErrorResponse "参数无效"
// @Failure 401 {object} handler.ErrorResponse "未登录"
// @Failure 403 {object} handler.ErrorResponse "权限不足"
// @Failure 404 {object} handler.ErrorResponse "知识库或文档不可用"
// @Failure 500 {object} handler.ErrorResponse "处理失败"
// @Router /knowledge-bases/{id}/document-updates [get]
func (h *KnowledgeHandler) ListDocumentUpdates(c *gin.Context) {
	ctx := c.Request.Context()
	kb := c.Param("id")
	var f types.UpdateFilter
	if c.ShouldBindQuery(&f) != nil {
		c.Error(app.NewBadRequestError("筛选条件无效"))
		return
	}
	data, e := h.kgService.ListDocumentUpdates(ctx, kb, c.DefaultQuery("tab", "pending"), f)
	updateResponse(c, data, e)
}

// CompareDocuments godoc
// @Summary 获取归入信息和深度检测匹配的分块
// @Description 仅深度检测命中且两侧修订未变时返回 blocks。其他情况只返回文档元数据和候选项。
// @Tags 知识管理
// @Security Bearer
// @Param id path string true "知识库 ID"
// @Param source query string true "文档"
// @Param target query string false "目标文档"
// @Success 200 {object} handler.DataResponse{data=handler.DocumentComparison}
// @Failure 400 {object} handler.ErrorResponse "参数无效"
// @Failure 401 {object} handler.ErrorResponse "未登录"
// @Failure 403 {object} handler.ErrorResponse "权限不足"
// @Failure 404 {object} handler.ErrorResponse "知识库或文档不可用"
// @Failure 500 {object} handler.ErrorResponse "处理失败"
// @Failure 409 {object} handler.ErrorResponse "文档已变更"
// @Router /knowledge-bases/{id}/document-updates/compare [get]
func (h *KnowledgeHandler) CompareDocuments(c *gin.Context) {
	ctx := c.Request.Context()
	kb := c.Param("id")
	data, e := h.kgService.CompareDocuments(ctx, kb, c.Query("source"), c.Query("target"))
	updateResponse(c, data, e)
}

// DetectDocuments godoc
// @Summary 检测文档
// @Tags 知识管理
// @Security Bearer
// @Param id path string true "知识库 ID"
// @Param body body types.DocumentDetection true "检测范围"
// @Success 200 {object} handler.DataResponse{data=integer}
// @Failure 400 {object} handler.ErrorResponse "参数无效"
// @Failure 401 {object} handler.ErrorResponse "未登录"
// @Failure 403 {object} handler.ErrorResponse "权限不足"
// @Failure 404 {object} handler.ErrorResponse "知识库或文档不可用"
// @Failure 500 {object} handler.ErrorResponse "处理失败"
// @Router /knowledge-bases/{id}/document-updates/detect [post]
func (h *KnowledgeHandler) DetectDocuments(c *gin.Context) {
	ctx := c.Request.Context()
	kb := c.Param("id")
	var d types.DocumentDetection
	if c.ShouldBindJSON(&d) != nil || d.Mode == "" {
		c.Error(app.NewBadRequestError("检测参数无效"))
		return
	}
	data, e := h.kgService.DetectDocuments(ctx, kb, d)
	updateResponse(c, data, e)
}

// ResolveDocumentUpdates godoc
// @Summary 处理文档更新
// @Description 每批 1 至 100 项，归入仅支持单项。请逐项检查 success 与 error。
// @Tags 知识管理
// @Security Bearer
// @Param id path string true "知识库 ID"
// @Param body body types.UpdateDecision true "操作"
// @Success 200 {object} handler.DataResponse{data=[]handler.DocumentActionResult}
// @Failure 400 {object} handler.ErrorResponse "参数无效"
// @Failure 401 {object} handler.ErrorResponse "未登录"
// @Failure 403 {object} handler.ErrorResponse "权限不足"
// @Failure 404 {object} handler.ErrorResponse "知识库或文档不可用"
// @Failure 500 {object} handler.ErrorResponse "处理失败"
// @Router /knowledge-bases/{id}/document-updates/batch [post]
func (h *KnowledgeHandler) ResolveDocumentUpdates(c *gin.Context) {
	ctx := c.Request.Context()
	kb := c.Param("id")
	var d types.UpdateDecision
	if c.ShouldBindJSON(&d) != nil {
		c.Error(app.NewBadRequestError("操作无效"))
		return
	}
	data, e := h.kgService.ResolveDocumentUpdates(ctx, kb, d)
	updateResponse(c, data, e)
}

// UploadDocumentVersion godoc
// @Summary 上传新版本
// @Description 返回已接收的文档，后台完成解析和发布。相同批次及文件标识用于重试。
// @Tags 知识管理
// @Security Bearer
// @Param id path string true "知识库 ID"
// @Param knowledge_id path string true "文档 ID"
// @Accept multipart/form-data
// @Param file formData file true "文件"
// @Param target_revision formData string true "当前修订"
// @Param note formData string false "备注"
// @Param detection_batch_id formData string false "上传批次"
// @Param upload_item_id formData string false "文件标识"
// @Success 200 {object} handler.DataResponse{data=types.Knowledge}
// @Failure 400 {object} handler.ErrorResponse "参数无效"
// @Failure 401 {object} handler.ErrorResponse "未登录"
// @Failure 403 {object} handler.ErrorResponse "权限不足"
// @Failure 404 {object} handler.ErrorResponse "知识库或文档不可用"
// @Failure 500 {object} handler.ErrorResponse "处理失败"
// @Failure 507 {object} handler.ErrorResponse "存储空间不足"
// @Failure 409 {object} handler.ErrorResponse "版本冲突"
// @Router /knowledge-bases/{id}/knowledge/{knowledge_id}/versions [post]
func (h *KnowledgeHandler) UploadDocumentVersion(c *gin.Context) {
	h.CreateKnowledgeFromFile(c)
}

// ListDocumentVersions godoc
// @Summary 版本历史
// @Tags 知识管理
// @Security Bearer
// @Param id path string true "知识库 ID"
// @Param knowledge_id path string true "文档 ID"
// @Param page query int false "页码，每页 20 个版本" minimum(1) maximum(1000000) default(1)
// @Param number query int false "对比版本"
// @Success 200 {object} handler.DataResponse{data=handler.DocumentHistory}
// @Failure 400 {object} handler.ErrorResponse "参数无效"
// @Failure 401 {object} handler.ErrorResponse "未登录"
// @Failure 403 {object} handler.ErrorResponse "权限不足"
// @Failure 404 {object} handler.ErrorResponse "知识库或文档不可用"
// @Failure 500 {object} handler.ErrorResponse "处理失败"
// @Router /knowledge-bases/{id}/knowledge/{knowledge_id}/versions [get]
func (h *KnowledgeHandler) ListDocumentVersions(c *gin.Context) {
	ctx := c.Request.Context()
	kb := c.Param("id")
	n := 0
	if value, ok := c.GetQuery("number"); ok {
		var err error
		n, err = strconv.Atoi(value)
		if err != nil || n < 1 {
			c.Error(app.NewBadRequestError("版本号无效"))
			return
		}
	}
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 1000000 {
		c.Error(app.NewBadRequestError("页码无效"))
		return
	}
	data, e := h.kgService.ListDocumentVersions(ctx, kb, c.Param("knowledge_id"), n, page)
	updateResponse(c, data, e)
}

// DownloadDocumentVersion godoc
// @Summary 下载版本
// @Tags 知识管理
// @Security Bearer
// @Param id path string true "知识库 ID"
// @Param knowledge_id path string true "文档 ID"
// @Param number path int true "版本号"
// @Produce application/octet-stream
// @Header 200 {string} Content-Disposition "原件文件名"
// @Success 200 {file} binary
// @Failure 400 {object} handler.ErrorResponse "参数无效"
// @Failure 401 {object} handler.ErrorResponse "未登录"
// @Failure 403 {object} handler.ErrorResponse "权限不足"
// @Failure 404 {object} handler.ErrorResponse "知识库或文档不可用"
// @Failure 500 {object} handler.ErrorResponse "处理失败"
// @Router /knowledge-bases/{id}/knowledge/{knowledge_id}/versions/{number}/download [get]
func (h *KnowledgeHandler) DownloadDocumentVersion(c *gin.Context) {
	ctx := c.Request.Context()
	kb := c.Param("id")
	n, e := strconv.Atoi(c.Param("number"))
	if e != nil || n < 1 {
		c.Error(app.NewBadRequestError("版本号无效"))
		return
	}
	r, file, e := h.kgService.DownloadDocumentVersion(ctx, kb, c.Param("knowledge_id"), n)
	if e != nil {
		updateResponse(c, nil, e)
		return
	}
	defer r.Close()
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file}))
	c.Header("Content-Type", "application/octet-stream")
	_, _ = io.Copy(c.Writer, r)
}

// RestoreDocumentVersion godoc
// @Summary 恢复版本
// @Tags 知识管理
// @Security Bearer
// @Param id path string true "知识库 ID"
// @Param knowledge_id path string true "文档 ID"
// @Param number path int true "版本号"
// @Param body body types.UpdateSelection true "当前修订"
// @Success 200 {object} handler.DataResponse{data=integer}
// @Failure 400 {object} handler.ErrorResponse "参数无效"
// @Failure 401 {object} handler.ErrorResponse "未登录"
// @Failure 403 {object} handler.ErrorResponse "权限不足"
// @Failure 404 {object} handler.ErrorResponse "知识库或文档不可用"
// @Failure 500 {object} handler.ErrorResponse "处理失败"
// @Failure 409 {object} handler.ErrorResponse "版本冲突"
// @Router /knowledge-bases/{id}/knowledge/{knowledge_id}/versions/{number}/restore [post]
func (h *KnowledgeHandler) RestoreDocumentVersion(c *gin.Context) {
	ctx := c.Request.Context()
	kb := c.Param("id")
	n, e := strconv.Atoi(c.Param("number"))
	if e != nil || n < 1 {
		c.Error(app.NewBadRequestError("版本号无效"))
		return
	}
	var d types.UpdateSelection
	if c.ShouldBindJSON(&d) != nil || d.TargetRevision == "" {
		c.Error(app.NewBadRequestError("缺少当前修订"))
		return
	}
	data, e := h.kgService.RestoreDocumentVersion(ctx, kb, c.Param("knowledge_id"), n, d.TargetRevision)
	updateResponse(c, data, e)
}

// DocumentUpdatePage 只有 summary 视图返回 pending。
type DocumentUpdatePage struct {
	Pending int64               `json:"pending,omitempty"`
	Total   int64               `json:"total,omitempty"`
	Items   []DocumentUpdateRow `json:"items,omitempty"`
}
type DocumentUpdateRow struct {
	HasBlocks      bool     `json:"has_blocks,omitempty"`
	ID             string   `json:"id"`
	Revision       int      `json:"revision"`
	KnowledgeID    string   `json:"knowledge_id"`
	FileName       string   `json:"file_name"`
	FileType       string   `json:"file_type"`
	FolderPath     string   `json:"folder_path"`
	CreatedAt      string   `json:"created_at" format:"date-time"`
	UpdatedAt      string   `json:"updated_at,omitempty" format:"date-time"`
	DetectedAt     string   `json:"detected_at,omitempty" format:"date-time"`
	ProcessedAt    *string  `json:"processed_at,omitempty" format:"date-time" extensions:"x-nullable"`
	BatchID        string   `json:"batch_id"`
	Actor          string   `json:"actor"`
	Processor      string   `json:"processor,omitempty"`
	Mode           string   `json:"mode" enums:"off,quick,deep"`
	Threshold      int      `json:"threshold" minimum:"1" maximum:"100"`
	Status         string   `json:"status" enums:"pending,waiting,running,completed,duplicate,failed,cancelled,independent,ignored,merged,superseded"`
	ErrorMessage   string   `json:"error_message,omitempty"`
	MatchType      string   `json:"match_type,omitempty" enums:"file,text,similar,manual"`
	SourceRevision string   `json:"source_revision,omitempty"`
	TargetID       *string  `json:"target_id,omitempty" extensions:"x-nullable"`
	TargetName     *string  `json:"target_name,omitempty" extensions:"x-nullable"`
	Similarity     *float64 `json:"similarity,omitempty" extensions:"x-nullable"`
}
type DocumentComparison struct {
	Blocks         []types.DocumentBlock `json:"blocks,omitempty"`
	SourceName     string                `json:"source_name"`
	SourceRevision string                `json:"source_revision"`
	SourceEdited   bool                  `json:"source_edited"`
	HasHistory     bool                  `json:"has_history"`
	TargetName     string                `json:"target_name,omitempty"`
	TargetRevision string                `json:"target_revision,omitempty"`
	TargetEdited   bool                  `json:"target_edited,omitempty"`
	Candidates     []DocumentCandidate   `json:"candidates"`
}
type DocumentCandidate struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	FileName       string   `json:"file_name"`
	Revision       string   `json:"revision"`
	Similarity     float64  `json:"similarity"`
	SourceCoverage *float64 `json:"source_coverage" extensions:"x-nullable"`
	TargetCoverage *float64 `json:"target_coverage" extensions:"x-nullable"`
}
type DocumentActionResult struct {
	ID      string `json:"id"`
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty" enums:"has_history,conflict,unavailable,invalid,forbidden,failed"`
}
type DocumentHistory struct {
	CurrentName string                  `json:"current_name"`
	Revision    string                  `json:"revision"`
	Total       int                     `json:"total"`
	Versions    []types.DocumentVersion `json:"versions"`
	Text        string                  `json:"text,omitempty"`
	Current     string                  `json:"current,omitempty"`
}
