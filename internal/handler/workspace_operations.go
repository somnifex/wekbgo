package handler

import (
	"net/http"
	"strconv"

	"github.com/somnifex/wekbgo/internal/handler/dto"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/gin-gonic/gin"
)

// WorkspaceResponse wraps the authenticated workspace profile.
type WorkspaceResponse struct {
	Success bool                `json:"success"`
	Data    *dto.TenantResponse `json:"data"`
}

// bindCurrentWorkspace pins the existing handlers to the authenticated caller,
// even for system administrators. No model-supplied workspace ID is accepted.
func bindCurrentWorkspace(c *gin.Context) bool {
	id := types.CallerFromContext(c.Request.Context()).TenantID
	if id == 0 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "workspace context missing"})
		return false
	}
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatUint(id, 10)}}
	return true
}

// GetCurrentWorkspace godoc
// @Summary 查询当前空间信息
// @Tags 空间管理
// @Produce json
// @Success 200 {object} WorkspaceResponse
// @Security Bearer
// @Router /tenants/current [get]
func (h *TenantHandler) GetCurrentWorkspace(c *gin.Context) {
	if bindCurrentWorkspace(c) {
		h.GetTenant(c)
	}
}

// UpdateCurrentWorkspace godoc
// @Summary 修改当前空间基本信息
// @Tags 空间管理
// @Accept json
// @Produce json
// @Param request body updateTenantRequest true "需要修改的名称或描述"
// @Success 200 {object} WorkspaceResponse
// @Security Bearer
// @Router /tenants/current [patch]
func (h *TenantHandler) UpdateCurrentWorkspace(c *gin.Context) {
	if bindCurrentWorkspace(c) {
		h.UpdateTenant(c)
	}
}

// WorkspaceMembersResponse describes the existing paginated member response.
type WorkspaceMembersResponse struct {
	Members  []types.TenantMemberResponse `json:"members"`
	Total    int64                        `json:"total"`
	Page     int                          `json:"page"`
	PageSize int                          `json:"page_size"`
}

// ListCurrentWorkspaceMembers godoc
// @Summary 查询当前空间成员
// @Tags 空间成员
// @Produce json
// @Param q query string false "按邮箱或用户名筛选"
// @Param page query int false "页码，从 1 开始" default(1) minimum(1)
// @Param page_size query int false "每页成员数量" default(20) minimum(1) maximum(100)
// @Success 200 {object} DataResponse{data=WorkspaceMembersResponse}
// @Security Bearer
// @Router /tenants/current/members [get]
func (h *TenantMemberHandler) ListCurrentWorkspaceMembers(c *gin.Context) {
	if bindCurrentWorkspace(c) {
		h.ListMembers(c)
	}
}
