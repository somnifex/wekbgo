package handler

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/xuri/excelize/v2"
	"io"
	"path/filepath"
	"strconv"
	"strings"
)

func (h *KnowledgeBaseHandler) evaluation(c *gin.Context, op string) {
	var in types.EvaluationInput
	id := c.Param("dataset_id")
	if id == "" {
		id = c.Param("run_id")
	}
	limitJSONBody(c, 4<<20)
	switch op {
	case "import":
		file, e := c.FormFile("file")
		if e != nil {
			_ = c.Error(apperrors.NewBadRequestError("file required"))
			return
		}
		src, e := file.Open()
		if e != nil {
			_ = c.Error(apperrors.NewBadRequestError("invalid file"))
			return
		}
		defer src.Close()
		in.Items, e = readEvaluation(src, strings.ToLower(filepath.Ext(file.Filename)))
		if e != nil || len(in.Items) == 0 {
			_ = c.Error(apperrors.NewBadRequestError("invalid evaluation file or row count"))
			return
		}
	case "create", "update", "compare", "start":
		if e := c.ShouldBindJSON(&in); e != nil {
			_ = c.Error(apperrors.NewBadRequestError("invalid evaluation request"))
			return
		}
	case "dataset":
		if v := c.Query("version"); v != "" {
			n, e := strconv.Atoi(v)
			if e != nil || n < 1 {
				_ = c.Error(apperrors.NewBadRequestError("invalid version"))
				return
			}
			in.Version = n
		}
	}
	value, e := h.service.Evaluation(c.Request.Context(), c.Param("id"), op, id, in)
	if e != nil {
		if app, ok := apperrors.IsAppError(e); ok {
			_ = c.Error(app)
		} else {
			_ = c.Error(apperrors.NewInternalServerError("evaluation operation failed"))
		}
		return
	}
	if op == "export" {
		c.Header("Content-Disposition", "attachment; filename=retrieval-report.json")
	}
	c.JSON(200, gin.H{"success": true, "data": value})
}
func readEvaluation(src io.Reader, ext string) ([]types.RetrievalTest, error) {
	items := []types.RetrievalTest{}
	invalid := fmt.Errorf("invalid evaluation file")
	if ext == ".jsonl" {
		scan := bufio.NewScanner(src)
		for scan.Scan() {
			var row types.RetrievalTest
			if json.Unmarshal(scan.Bytes(), &row) != nil || len(items) >= 500 {
				return nil, invalid
			}
			items = append(items, row)
		}
		return items, scan.Err()
	}
	var rows [][]string
	switch ext {
	case ".xlsx":
		book, e := excelize.OpenReader(src, excelize.Options{UnzipSizeLimit: 16 << 20, UnzipXMLSizeLimit: 4 << 20})
		if e != nil {
			return nil, e
		}
		defer book.Close()
		sheet := book.GetSheetName(0)
		iterator, e := book.Rows(sheet)
		if e != nil {
			return nil, e
		}
		defer iterator.Close()
		for iterator.Next() {
			cells, e := iterator.Columns()
			if e != nil || len(rows) > 500 {
				return nil, invalid
			}
			rows = append(rows, cells)
		}
		if iterator.Error() != nil {
			return nil, invalid
		}
	case ".csv":
		reader := csv.NewReader(src)
		for {
			row, e := reader.Read()
			if e == io.EOF {
				break
			}
			if e != nil || len(rows) > 500 {
				return nil, invalid
			}
			rows = append(rows, row)
		}
	default:
		return nil, invalid
	}
	if len(rows) < 2 || strings.TrimPrefix(strings.Join(rows[0], ","), "\ufeff") != "query,kind,expected" {
		return nil, invalid
	}
	for _, row := range rows[1:] {
		if len(row) < 2 || len(row) > 3 {
			return nil, invalid
		}
		item := types.RetrievalTest{Search: types.UnifiedQuery{Query: row[0]}, Kind: row[1]}
		if len(row) == 3 && row[2] != "" {
			item.Expected = strings.Split(row[2], "|")
		} else {
			item.NoAnswer = true
		}
		items = append(items, item)
	}
	return items, nil
}

// @Summary 列出评测集
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/datasets [get]
func (h *KnowledgeBaseHandler) EvaluationDatasets(c *gin.Context) { h.evaluation(c, "datasets") }

// @Summary 新建评测集
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Accept json
// @Param request body types.EvaluationInput true "评测参数"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/datasets [post]
func (h *KnowledgeBaseHandler) EvaluationCreate(c *gin.Context) { h.evaluation(c, "create") }

// @Summary 读取评测集
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Param dataset_id path string true "资源 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/datasets/{dataset_id} [get]
func (h *KnowledgeBaseHandler) EvaluationDataset(c *gin.Context) { h.evaluation(c, "dataset") }

// @Summary 保存评测集新版本
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Param dataset_id path string true "资源 ID"
// @Accept json
// @Param request body types.EvaluationInput true "评测参数"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/datasets/{dataset_id} [patch]
func (h *KnowledgeBaseHandler) EvaluationUpdate(c *gin.Context) { h.evaluation(c, "update") }

// @Summary 归档评测集
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Param dataset_id path string true "资源 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/datasets/{dataset_id} [delete]
func (h *KnowledgeBaseHandler) EvaluationDelete(c *gin.Context) { h.evaluation(c, "delete") }

// @Summary 列出评测集版本
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Param dataset_id path string true "资源 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/datasets/{dataset_id}/versions [get]
func (h *KnowledgeBaseHandler) EvaluationVersions(c *gin.Context) { h.evaluation(c, "versions") }

// @Summary 导入评测题目
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Param dataset_id path string true "资源 ID"
// @Accept multipart/form-data
// @Param file formData file true "CSV、XLSX 或 JSONL"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/datasets/{dataset_id}/import [post]
func (h *KnowledgeBaseHandler) EvaluationImport(c *gin.Context) { h.evaluation(c, "import") }

// @Summary 提交批量检索评测
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Accept json
// @Param request body types.EvaluationInput true "评测参数"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/runs [post]
func (h *KnowledgeBaseHandler) EvaluationStart(c *gin.Context) { h.evaluation(c, "start") }

// @Summary 列出评测任务
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/runs [get]
func (h *KnowledgeBaseHandler) EvaluationRuns(c *gin.Context) { h.evaluation(c, "runs") }

// @Summary 读取评测报告
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Param run_id path string true "资源 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/runs/{run_id} [get]
func (h *KnowledgeBaseHandler) EvaluationReport(c *gin.Context) { h.evaluation(c, "report") }

// @Summary 查看逐题评测结果
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Param run_id path string true "资源 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/runs/{run_id}/items [get]
func (h *KnowledgeBaseHandler) EvaluationItems(c *gin.Context) { h.evaluation(c, "items") }

// @Summary 取消评测任务
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Param run_id path string true "资源 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/runs/{run_id}/cancel [post]
func (h *KnowledgeBaseHandler) EvaluationCancel(c *gin.Context) { h.evaluation(c, "cancel") }

// @Summary 导出评测报告
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Param run_id path string true "资源 ID"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/runs/{run_id}/export [get]
func (h *KnowledgeBaseHandler) EvaluationExport(c *gin.Context) { h.evaluation(c, "export") }

// @Summary 同版本实验对比
// @Tags 检索评测
// @Produce json
// @Param id path string true "知识库 ID"
// @Accept json
// @Param request body types.EvaluationInput true "评测参数"
// @Success 200 {object} handler.DataResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","allOf":["retrieve","run_evaluations"]}
// @Router /knowledge-bases/{id}/evaluations/compare [post]
func (h *KnowledgeBaseHandler) EvaluationCompare(c *gin.Context) { h.evaluation(c, "compare") }
