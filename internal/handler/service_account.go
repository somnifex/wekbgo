package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

// ServiceAccountHandler exposes system-admin-only service account management routes.
type ServiceAccountHandler struct {
	svc interfaces.ServiceAccountService
}

func NewServiceAccountHandler(svc interfaces.ServiceAccountService) *ServiceAccountHandler {
	return &ServiceAccountHandler{svc: svc}
}

// @Summary 列出服务账号
// @Tags 服务账号
// @Produce json
// @Success 200 {object} DataResponse{data=[]interfaces.ServiceAccountDetail}
// @Security Bearer
// @Router /system/admin/service-accounts [get]
func (h *ServiceAccountHandler) List(c *gin.Context) {
	items, err := h.svc.List(c.Request.Context())
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}

// @Summary 获取服务账号
// @Tags 服务账号
// @Produce json
// @Param id path string true "id"
// @Success 200 {object} DataResponse{data=interfaces.ServiceAccountDetail}
// @Security Bearer
// @Router /system/admin/service-accounts/{id} [get]
func (h *ServiceAccountHandler) Get(c *gin.Context) {
	item, err := h.svc.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": item})
}

// @Summary 创建服务账号
// @Tags 服务账号
// @Produce json
// @Accept json
// @Param request body interfaces.CreateServiceAccountRequest true "配置"
// @Success 201 {object} DataResponse{data=interfaces.ServiceAccountDetail}
// @Security Bearer
// @Router /system/admin/service-accounts [post]
func (h *ServiceAccountHandler) Create(c *gin.Context) {
	var req interfaces.CreateServiceAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	item, err := h.svc.Create(c.Request.Context(), req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": item})
}

// @Summary 更新服务账号
// @Tags 服务账号
// @Produce json
// @Param id path string true "id"
// @Accept json
// @Param request body interfaces.UpdateServiceAccountRequest true "配置"
// @Success 200 {object} DataResponse{data=interfaces.ServiceAccountDetail}
// @Security Bearer
// @Router /system/admin/service-accounts/{id} [put]
func (h *ServiceAccountHandler) Update(c *gin.Context) {
	var req interfaces.UpdateServiceAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	item, err := h.svc.Update(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": item})
}

// @Summary 删除服务账号
// @Tags 服务账号
// @Produce json
// @Param id path string true "id"
// @Success 200 {object} handler.SuccessResponse
// @Security Bearer
// @Router /system/admin/service-accounts/{id} [delete]
func (h *ServiceAccountHandler) Delete(c *gin.Context) {
	if err := h.svc.Delete(c.Request.Context(), c.Param("id")); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

type grantRoleRequest struct {
	RoleID string `json:"role_id"`
}

// @Summary 分配服务账号角色
// @Tags 服务账号
// @Produce json
// @Param id path string true "id"
// @Accept json
// @Param request body grantRoleRequest true "配置"
// @Success 201 {object} DataResponse{data=interfaces.ServiceAccountRoleView}
// @Security Bearer
// @Router /system/admin/service-accounts/{id}/roles [post]
func (h *ServiceAccountHandler) GrantRole(c *gin.Context) {
	var body grantRoleRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	item, err := h.svc.GrantRole(c.Request.Context(), c.Param("id"), body.RoleID)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": item})
}

// @Summary 撤销服务账号角色
// @Tags 服务账号
// @Produce json
// @Param id path string true "id"
// @Param sa_role_id path string true "sa_role_id"
// @Success 200 {object} handler.SuccessResponse
// @Security Bearer
// @Router /system/admin/service-accounts/{id}/roles/{sa_role_id} [delete]
func (h *ServiceAccountHandler) RevokeRole(c *gin.Context) {
	if err := h.svc.RevokeRole(c.Request.Context(), c.Param("id"), c.Param("sa_role_id")); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// @Summary 列出服务账号密钥
// @Tags 服务账号
// @Produce json
// @Param id path string true "id"
// @Success 200 {object} DataResponse{data=[]apiKeyResponse}
// @Security Bearer
// @Router /system/admin/service-accounts/{id}/api-keys [get]
func (h *ServiceAccountHandler) ListKeys(c *gin.Context) {
	items, err := h.svc.ListKeys(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.Error(err)
		return
	}
	resp := make([]apiKeyResponse, 0, len(items))
	for _, key := range items {
		resp = append(resp, apiKeyForResponse(key))
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": resp})
}

// @Summary 预览服务账号密钥权限
// @Tags 服务账号
// @Produce json
// @Param id path string true "id"
// @Accept json
// @Param request body interfaces.IssueServiceAccountKeyRequest true "配置"
// @Success 200 {object} DataResponse{data=interfaces.CredentialScopePreview}
// @Security Bearer
// @Router /system/admin/service-accounts/{id}/credential-scope/preview [post]
func (h *ServiceAccountHandler) PreviewKeyScope(c *gin.Context) {
	var req interfaces.IssueServiceAccountKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	item, err := h.svc.PreviewKeyScope(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": item})
}

// @Summary 签发服务账号密钥
// @Tags 服务账号
// @Produce json
// @Param id path string true "id"
// @Accept json
// @Param request body interfaces.IssueServiceAccountKeyRequest true "配置"
// @Success 201 {object} DataResponse{data=apiKeyCreateResponse}
// @Security Bearer
// @Router /system/admin/service-accounts/{id}/api-keys [post]
func (h *ServiceAccountHandler) IssueKey(c *gin.Context) {
	var req interfaces.IssueServiceAccountKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	item, err := h.svc.IssueKey(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": apiKeyCreateResponse{
		apiKeyResponse: apiKeyForResponse(item.APIKey),
		Token:          item.Token,
	}})
}

// @Summary 撤销服务账号密钥
// @Tags 服务账号
// @Produce json
// @Param id path string true "id"
// @Param key_id path integer true "key_id"
// @Success 200 {object} handler.SuccessResponse
// @Security Bearer
// @Router /system/admin/service-accounts/{id}/api-keys/{key_id} [delete]
func (h *ServiceAccountHandler) RevokeKey(c *gin.Context) {
	keyID, err := strconv.ParseUint(c.Param("key_id"), 10, 64)
	if err != nil || keyID == 0 {
		c.Error(apperrors.NewBadRequestError("invalid key_id"))
		return
	}
	if err := h.svc.RevokeKey(c.Request.Context(), c.Param("id"), keyID); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}
