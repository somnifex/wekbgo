package handler

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/application/service"
	"github.com/somnifex/wekbgo/internal/config"
)

// DownloadModelCatalogTemplate serves the reference file without publishing it.
// @Summary 下载模型目录模板
// @Tags 模型管理
// @Description System administrator JWT only. Returns the reference file, independent of the published catalog.
// @Produce json
// @Success 200 {file} file "models.json"
// @Failure 401 {object} map[string]interface{}
// @Failure 403 {object} map[string]interface{}
// @Failure 404 {object} map[string]interface{}
// @Security Bearer
// @Router /system/admin/model-catalog/template [get]
func (h *SystemHandler) DownloadModelCatalogTemplate(c *gin.Context) {
	data, err := os.ReadFile(filepath.Join(config.ConfigDir(), "templates", "models.json"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Model catalog template unavailable"})
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("Content-Disposition", "attachment; filename=\"models.json\"")
	c.Data(http.StatusOK, "application/json", data)
}

// GetModelCatalog returns the published catalog and version history.
// @Summary 读取系统模型目录
// @Tags 模型管理
// @Description  System administrator JWT only; API keys are not accepted. Returns the effective
// @Description  catalog, the published document, version/baseline tokens, and the latest 20 published revisions.
// @Produce      json
// @Success      200  {object}  service.CatalogState
// @Failure      401  {object}  map[string]interface{}
// @Failure      403  {object}  map[string]interface{}
// @Failure      503  {object}  map[string]interface{}
// @Security Bearer
// @Router       /system/admin/model-catalog [get]
func (h *SystemHandler) GetModelCatalog(c *gin.Context) {
	state, err := h.modelCatalogSvc.State(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Model catalog is unavailable"})
		return
	}
	c.JSON(http.StatusOK, state)
}

// PreviewModelCatalog validates an overlay and returns the candidate catalog.
// @Summary 预览模型目录配置
// @Tags 模型管理
// @Description  System administrator JWT only; API keys are not accepted. Validates the overlay without publishing
// @Description  it. Supply the current version and baseline; stale values return 409. The response contains the
// @Description  candidate effective catalog and normalized overlay; history is null.
// @Accept       json
// @Produce      json
// @Param        request  body  service.CatalogUpdate  true  "Version, baseline and overlay object (max 1 MiB)"
// @Success      200  {object}  service.CatalogState
// @Failure      400  {object}  map[string]interface{}
// @Failure      401  {object}  map[string]interface{}
// @Failure      403  {object}  map[string]interface{}
// @Failure      409  {object}  map[string]interface{}
// @Failure      500  {object}  map[string]interface{}
// @Security Bearer
// @Router       /system/admin/model-catalog/preview [post]
func (h *SystemHandler) PreviewModelCatalog(c *gin.Context) { h.changeModelCatalog(c, false) }

// PublishModelCatalog validates, persists and applies an overlay.
// @Summary 发布模型目录配置
// @Tags 模型管理
// @Description  System administrator JWT only; API keys are not accepted. Validates and publishes a full replacement catalog
// @Description  revision using the current version and baseline. Stale values return 409. To restore a historical
// @Description  configuration, submit its overlay with the current version and baseline.
// @Accept       json
// @Produce      json
// @Param        request  body  service.CatalogUpdate  true  "Version, baseline and overlay object (max 1 MiB)"
// @Success      200  {object}  service.CatalogState
// @Failure      400  {object}  map[string]interface{}
// @Failure      401  {object}  map[string]interface{}
// @Failure      403  {object}  map[string]interface{}
// @Failure      409  {object}  map[string]interface{}
// @Failure      500  {object}  map[string]interface{}
// @Security Bearer
// @Router       /system/admin/model-catalog [put]
func (h *SystemHandler) PublishModelCatalog(c *gin.Context) { h.changeModelCatalog(c, true) }

func (h *SystemHandler) changeModelCatalog(c *gin.Context, publish bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxCatalogOverlayBytes+4096)
	var req service.CatalogUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid model catalog request (maximum 1 MiB)"})
		return
	}
	var state *service.CatalogState
	var err error
	if publish {
		state, err = h.modelCatalogSvc.Publish(c.Request.Context(), req)
	} else {
		state, err = h.modelCatalogSvc.Preview(c.Request.Context(), req)
	}
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrCatalogVersionConflict):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		case errors.Is(err, service.ErrInvalidCatalog):
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update model catalog"})
		}
		return
	}
	c.JSON(http.StatusOK, state)
}
