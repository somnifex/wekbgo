package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/storageallowlist"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

// storageTestErrorMessage returns a safe user-facing message for a storage
// connectivity test failure. Validation/AppError messages are already
// user-facing and are passed through, while raw driver/network errors are
// sanitized so they don't leak internal hostnames, IPs, ports or TLS details.
func storageTestErrorMessage(err error) string {
	var appErr *apperrors.AppError
	if errors.As(err, &appErr) {
		return appErr.Message
	}
	return sanitizeStorageCheckError(err)
}

type StorageBackendHandler struct {
	repo    interfaces.StorageBackendRepository
	service interfaces.StorageBackendService
}

func NewStorageBackendHandler(repo interfaces.StorageBackendRepository, service interfaces.StorageBackendService) *StorageBackendHandler {
	return &StorageBackendHandler{repo: repo, service: service}
}

type storageBackendRequest struct {
	Name     string                     `json:"name" binding:"required"`
	Provider string                     `json:"provider" binding:"required"`
	Config   types.StorageBackendConfig `json:"config"`
	Status   string                     `json:"status,omitempty"`
}

// Options godoc
// @Summary 列出知识库可选的存储实例
// @Tags 文件存储
// @Description Only ID, name, provider and status are included. The default ID is returned separately.
// @Produce json
// @Success 200 {object} handler.ListResponse
// @Security Bearer
// @Router /storage-backends/options [get]
func (h *StorageBackendHandler) Options(c *gin.Context) {
	backends, err := h.repo.List(c.Request.Context())
	if err != nil {
		c.Error(err)
		return
	}
	options := make([]gin.H, 0, len(backends))
	var defaultID *string
	for _, b := range backends {
		if b.Status != types.StorageBackendStatusActive {
			continue
		}
		options = append(options, gin.H{"id": b.ID, "name": b.Name, "provider": b.Provider, "status": b.Status})
		if b.IsDefault {
			defaultID = &b.ID
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": options, "default_storage_backend_id": defaultID})
}

// List godoc
// @Summary 列出存储实例
// @Tags 文件存储
// @Description  List all storage backend instances, with credentials masked. The system default backend id is returned alongside the list.
// @Produce      json
// @Success      200  {object}  handler.ListResponse   "List of storage backends and default_storage_backend_id"
// @Failure      401  {object}  map[string]interface{}   "Unauthorized"
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_storage_backends"]}
// @Router       /storage-backends [get]
func (h *StorageBackendHandler) List(c *gin.Context) {

	backends, err := h.repo.List(c.Request.Context())
	if err != nil {
		c.Error(err)
		return
	}
	result := make([]types.StorageBackend, 0, len(backends))
	for _, backend := range backends {
		result = append(result, types.NewStorageBackendResponse(backend))
	}
	var defaultID *string
	for _, b := range backends {
		if b.IsDefault {
			defaultID = &b.ID
			break
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": result, "default_storage_backend_id": defaultID})
}

// Get godoc
// @Summary 获取存储实例
// @Tags 文件存储
// @Description  Retrieve a single storage backend by ID. Credentials are masked.
// @Produce      json
// @Param        id   path      string  true  "Storage backend ID"
// @Success      200  {object}  handler.DataResponse{data=types.StorageBackend}   "Storage backend details"
// @Failure      401  {object}  map[string]interface{}   "Unauthorized"
// @Failure      404  {object}  handler.ErrorResponse          "Storage backend not found"
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_storage_backends"]}
// @Router       /storage-backends/{id} [get]
func (h *StorageBackendHandler) Get(c *gin.Context) {
	backend, err := h.repo.GetByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.Error(err)
		return
	}
	if backend == nil {
		c.Error(apperrors.NewNotFoundError("storage backend not found"))
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": types.NewStorageBackendResponse(backend)})
}

// Create godoc
// @Summary 创建存储实例
// @Tags 文件存储
// @Description  Register a new object/file storage instance. The configuration is validated and a connectivity test is run before the backend is persisted.
// @Accept       json
// @Produce      json
// @Param        request  body      storageBackendRequest    true  "Storage backend configuration"
// @Success      201      {object}  handler.DataResponse{data=types.StorageBackend}   "Created storage backend"
// @Failure      400      {object}  handler.ErrorResponse          "Invalid request, validation, or connectivity test failure"
// @Failure      401      {object}  map[string]interface{}   "Unauthorized"
// @Failure      409      {object}  handler.ErrorResponse          "A storage backend with this name already exists"
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_storage_backends"]}
// @Router       /storage-backends [post]
func (h *StorageBackendHandler) Create(c *gin.Context) {
	var req storageBackendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	backend := &types.StorageBackend{Name: req.Name, Provider: req.Provider, Config: req.Config, Status: req.Status}
	if err := h.service.Create(c.Request.Context(), backend); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": types.NewStorageBackendResponse(backend)})
}

// Update godoc
// @Summary 更新存储实例
// @Tags 文件存储
// @Description  Update a storage backend's mutable fields (name, credentials, status). Provider and physical location (endpoint, region, bucket, path prefix) are immutable; use storage migration to move data. Environment-sourced backends are read-only. Redacted secret placeholders preserve the stored credentials.
// @Accept       json
// @Produce      json
// @Param        id       path      string                   true  "Storage backend ID"
// @Param        request  body      storageBackendRequest    true  "Updated storage backend fields"
// @Success      200      {object}  handler.DataResponse{data=types.StorageBackend}   "Updated storage backend"
// @Failure      400      {object}  handler.ErrorResponse          "Immutable field change, read-only backend, validation, or connectivity failure"
// @Failure      401      {object}  map[string]interface{}   "Unauthorized"
// @Failure      404      {object}  handler.ErrorResponse          "Storage backend not found"
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_storage_backends"]}
// @Router       /storage-backends/{id} [put]
func (h *StorageBackendHandler) Update(c *gin.Context) {
	var req storageBackendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	backend := &types.StorageBackend{ID: c.Param("id"), Name: req.Name, Provider: req.Provider, Config: req.Config, Status: req.Status}
	if err := h.service.Update(c.Request.Context(), backend); err != nil {
		c.Error(err)
		return
	}
	updated, err := h.repo.GetByID(c.Request.Context(), backend.ID)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": types.NewStorageBackendResponse(updated)})
}

// Delete godoc
// @Summary 删除存储实例
// @Tags 文件存储
// @Description  Soft-delete a storage backend. A backend that is the system default, still bound to knowledge bases, environment-sourced, or a legacy alias cannot be deleted.
// @Produce      json
// @Param        id   path      string  true  "Storage backend ID"
// @Success      200  {object}  handler.SuccessResponse   "Deletion success"
// @Failure      400  {object}  handler.ErrorResponse          "Backend is default, bound, read-only, or legacy alias"
// @Failure      401  {object}  map[string]interface{}   "Unauthorized"
// @Failure      404  {object}  handler.ErrorResponse          "Storage backend not found"
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_storage_backends"]}
// @Router       /storage-backends/{id} [delete]
func (h *StorageBackendHandler) Delete(c *gin.Context) {
	if err := h.service.Delete(c.Request.Context(), c.Param("id")); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// SetDefault godoc
// @Summary 设置默认存储实例
// @Tags 文件存储
// @Description  Mark a storage backend as the system default. Only an active backend can become the default. New knowledge bases without an explicit binding use the default.
// @Produce      json
// @Param        id   path      string  true  "Storage backend ID"
// @Success      200  {object}  handler.SuccessResponse   "Default set successfully"
// @Failure      400  {object}  handler.ErrorResponse          "Backend is not active"
// @Failure      401  {object}  map[string]interface{}   "Unauthorized"
// @Failure      404  {object}  handler.ErrorResponse          "Storage backend not found"
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_storage_backends"]}
// @Router       /storage-backends/{id}/default [put]
func (h *StorageBackendHandler) SetDefault(c *gin.Context) {
	if err := h.service.SetDefault(c.Request.Context(), c.Param("id")); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// TestRaw godoc
// @Summary 测试存储连接配置
// @Tags 文件存储
// @Description  Test connectivity for the provided storage configuration without persisting it. Returns success=false with a sanitized error message on failure (the HTTP status stays 200).
// @Accept       json
// @Produce      json
// @Param        request  body      storageBackendRequest    true  "Storage backend configuration to test"
// @Success      200      {object}  handler.SuccessErrorResponse   "Connectivity test result (success, error)"
// @Failure      400      {object}  handler.ErrorResponse          "Invalid request or validation error"
// @Failure      401      {object}  map[string]interface{}   "Unauthorized"
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_storage_backends"]}
// @Router       /storage-backends/test [post]
func (h *StorageBackendHandler) TestRaw(c *gin.Context) {
	var req storageBackendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	backend := &types.StorageBackend{Name: req.Name, Provider: req.Provider, Config: req.Config}
	if err := backend.Validate(); err != nil {
		c.Error(err)
		return
	}
	if err := h.service.Test(c.Request.Context(), backend); err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "error": storageTestErrorMessage(err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

type storageConnectionDraft struct {
	Config *types.StorageBackendConfig `json:"config"`
}

// TestByID godoc
// @Summary 测试存储实例或待保存的凭据
// @Tags 文件存储
// @Description Draft credentials are merged in memory. The storage destination cannot change.
// @Accept json
// @Param request body storageConnectionDraft false "Optional draft configuration"
// @Produce      json
// @Param        id   path      string  true  "Storage backend ID"
// @Success      200  {object}  handler.SuccessErrorResponse   "Connectivity test result (success, error)"
// @Failure      401  {object}  map[string]interface{}   "Unauthorized"
// @Failure      404  {object}  handler.ErrorResponse          "Storage backend not found"
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_storage_backends"]}
// @Router       /storage-backends/{id}/test [post]
func (h *StorageBackendHandler) TestByID(c *gin.Context) {
	backend, err := h.repo.GetByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.Error(err)
		return
	}
	if backend == nil {
		c.Error(apperrors.NewNotFoundError("storage backend not found"))
		return
	}
	if c.Request.ContentLength != 0 {
		var draft storageConnectionDraft
		if err := c.ShouldBindJSON(&draft); err != nil {
			c.Error(apperrors.NewBadRequestError("invalid storage configuration"))
			return
		}
		if config := draft.Config; config != nil {
			if backend.Source == types.StorageBackendSourceEnv || config.LocationKey(backend.Provider) != backend.Config.LocationKey(backend.Provider) {
				c.Error(apperrors.NewBadRequestError("storage destination cannot be changed"))
				return
			}
			copy := *backend
			copy.Config = config.MergeSecrets(backend.Config)
			backend = &copy
		}
	}
	if err := h.service.Test(c.Request.Context(), backend); err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "error": storageTestErrorMessage(err)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// Types godoc
// @Summary 列出存储服务类型
// @Tags 文件存储
// @Description  Return the storage provider types allowed by STORAGE_ALLOW_LIST for UI form generation (e.g. local, minio, cos, tos, s3, oss, ks3, obs).
// @Produce      json
// @Success      200  {object}  handler.DataResponse{data=[]string}   "List of allowed storage provider types"
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_storage_backends"]}
// @Router       /storage-backends/types [get]
func (h *StorageBackendHandler) Types(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"success": true, "data": storageallowlist.AllowedList()})
}
