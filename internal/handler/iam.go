package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
)

// IAMHandler exposes unified role, user-role, knowledge-base grant, and IAM audit endpoints.
type IAMHandler struct {
	db           *gorm.DB
	iamService   interfaces.IAMService
	auditService interfaces.AuditLogService
}

func NewIAMHandler(db *gorm.DB, iamService interfaces.IAMService, auditService interfaces.AuditLogService) *IAMHandler {
	return &IAMHandler{
		db:           db,
		iamService:   iamService,
		auditService: auditService,
	}
}

// @Summary 权限目录
// @Tags 角色与授权
// @Produce json
// @Success 200 {object} DataResponse{data=[]policy.ActionDefinition}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/permissions [get]
func (h *IAMHandler) PermissionCatalog(c *gin.Context) {
	catalog, err := h.iamService.PermissionCatalog(c.Request.Context())
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": catalog})
}

// @Summary 当前账号的管理权限
// @Tags 角色与授权
// @Produce json
// @Success 200 {object} DataResponse{data=interfaces.IAMSummary}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/me/summary [get]
func (h *IAMHandler) MyIAMSummary(c *gin.Context) {
	summary, err := h.iamService.MyIAMSummary(c.Request.Context())
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": summary})
}

// @Summary 查询角色
// @Tags 角色与授权
// @Produce json
// @Param kind query string false "kind"
// @Param status query string false "status"
// @Param keyword query string false "keyword"
// @Success 200 {object} DataResponse{data=[]interfaces.RoleDetail}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/roles [get]
func (h *IAMHandler) ListRoles(c *gin.Context) {
	roles, err := h.iamService.ListRoles(
		c.Request.Context(),
		c.Query("kind"),
		c.Query("status"),
		c.Query("keyword"),
	)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": roles})
}

// @Summary 获取角色
// @Tags 角色与授权
// @Produce json
// @Param role_id path string true "role_id"
// @Success 200 {object} DataResponse{data=interfaces.RoleDetail}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/roles/{role_id} [get]
func (h *IAMHandler) GetRole(c *gin.Context) {
	role, err := h.iamService.GetRole(c.Request.Context(), c.Param("role_id"))
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": role})
}

// @Summary 创建角色
// @Tags 角色与授权
// @Produce json
// @Accept json
// @Param request body interfaces.CreateRoleRequest true "配置"
// @Success 201 {object} DataResponse{data=interfaces.RoleDetail}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/roles [post]
func (h *IAMHandler) CreateRole(c *gin.Context) {
	var req interfaces.CreateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	role, err := h.iamService.CreateRole(c.Request.Context(), req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": role})
}

// @Summary 更新角色、权限和管理范围
// @Tags 角色与授权
// @Produce json
// @Param role_id path string true "role_id"
// @Accept json
// @Param request body interfaces.UpdateRoleRequest true "配置"
// @Success 200 {object} DataResponse{data=interfaces.RoleDetail}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/roles/{role_id} [put]
func (h *IAMHandler) UpdateRole(c *gin.Context) {
	var req interfaces.UpdateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	role, err := h.iamService.UpdateRole(c.Request.Context(), c.Param("role_id"), req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": role})
}

type setRoleStatusRequest struct {
	Status types.RoleStatus `json:"status"`
}

// @Summary 启用或停用角色
// @Tags 角色与授权
// @Produce json
// @Param role_id path string true "role_id"
// @Accept json
// @Param request body setRoleStatusRequest true "配置"
// @Success 200 {object} DataResponse{data=interfaces.RoleDetail}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/roles/{role_id}/status [patch]
func (h *IAMHandler) SetRoleStatus(c *gin.Context) {
	var body setRoleStatusRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	role, err := h.iamService.SetRoleStatus(c.Request.Context(), c.Param("role_id"), body.Status)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": role})
}

// @Summary 删除角色
// @Tags 角色与授权
// @Produce json
// @Param role_id path string true "role_id"
// @Success 200 {object} handler.SuccessResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/roles/{role_id} [delete]
func (h *IAMHandler) DeleteRole(c *gin.Context) {
	if err := h.iamService.DeleteRole(c.Request.Context(), c.Param("role_id")); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

type setRolePermissionsRequest struct {
	Permissions []interfaces.RolePermissionInput `json:"permissions"`
}

// @Summary 设置角色权限
// @Tags 角色与授权
// @Produce json
// @Param role_id path string true "role_id"
// @Accept json
// @Param request body setRolePermissionsRequest true "配置"
// @Success 200 {object} DataResponse{data=interfaces.RoleDetail}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/roles/{role_id}/permissions [put]
func (h *IAMHandler) SetRolePermissions(c *gin.Context) {
	var body setRolePermissionsRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	role, err := h.iamService.SetRolePermissions(c.Request.Context(), c.Param("role_id"), body.Permissions)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": role})
}

type setRoleScopesRequest struct {
	Scopes []interfaces.RoleScopeInput `json:"scopes"`
}

// @Summary 设置角色管理范围
// @Tags 角色与授权
// @Produce json
// @Param role_id path string true "role_id"
// @Accept json
// @Param request body setRoleScopesRequest true "配置"
// @Success 200 {object} DataResponse{data=interfaces.RoleDetail}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/roles/{role_id}/scopes [put]
func (h *IAMHandler) SetRoleScopes(c *gin.Context) {
	var body setRoleScopesRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	role, err := h.iamService.SetRoleScopes(c.Request.Context(), c.Param("role_id"), body.Scopes)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": role})
}

// @Summary 查看角色影响范围
// @Tags 角色与授权
// @Produce json
// @Param role_id path string true "role_id"
// @Success 200 {object} DataResponse{data=interfaces.RoleImpactPreview}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/roles/{role_id}/impact [get]
func (h *IAMHandler) PreviewRoleImpact(c *gin.Context) {
	preview, err := h.iamService.PreviewRoleImpact(c.Request.Context(), c.Param("role_id"))
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": preview})
}

// @Summary 查询用户角色
// @Tags 角色与授权
// @Produce json
// @Param user_id path string true "user_id"
// @Param include_revoked query boolean false "include_revoked"
// @Success 200 {object} DataResponse{data=[]interfaces.UserRoleView}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/users/{user_id}/roles [get]
func (h *IAMHandler) ListUserRoles(c *gin.Context) {
	includeRevoked := strings.EqualFold(strings.TrimSpace(c.Query("include_revoked")), "true") || c.Query("include_revoked") == "1"
	items, err := h.iamService.ListUserRoles(c.Request.Context(), c.Param("user_id"), includeRevoked)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}

// @Summary 分配用户角色
// @Tags 角色与授权
// @Produce json
// @Param user_id path string true "user_id"
// @Accept json
// @Param request body interfaces.GrantUserRoleRequest true "配置"
// @Success 201 {object} DataResponse{data=interfaces.UserRoleView}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/users/{user_id}/roles [post]
func (h *IAMHandler) GrantUserRole(c *gin.Context) {
	var req interfaces.GrantUserRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	item, err := h.iamService.GrantUserRole(c.Request.Context(), c.Param("user_id"), req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": item})
}

// @Summary 撤销用户角色
// @Tags 角色与授权
// @Produce json
// @Param user_id path string true "user_id"
// @Param user_role_id path string true "user_role_id"
// @Success 200 {object} handler.SuccessResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/users/{user_id}/roles/{user_role_id} [delete]
func (h *IAMHandler) RevokeUserRole(c *gin.Context) {
	if err := h.iamService.RevokeUserRole(c.Request.Context(), c.Param("user_id"), c.Param("user_role_id")); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// @Summary 查询本人角色
// @Tags 角色与授权
// @Produce json
// @Success 200 {object} DataResponse{data=[]interfaces.UserRoleView}
// @Security Bearer
// @Router /me/roles [get]
func (h *IAMHandler) ListMyRoles(c *gin.Context) {
	items, err := h.iamService.ListMyRoles(c.Request.Context())
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}

// @Summary 查看本人当前角色与知识库权限统计
// @Tags 角色与授权
// @Description 仅限本人网页登录会话。返回未撤销且角色未删除的分配记录、系统管理员身份和可见知识库统计。未生效、已过期和已停用的分配不贡献权限。
// @Produce json
// @Success 200 {object} DataResponse{data=interfaces.MyAccessSummary}
// @Header 200 {string} Cache-Control "no-store"
// @Failure 401 {object} AuthErrorResponse "未登录或凭据无效"
// @Failure 403 {object} AuthErrorResponse "不允许通过 API Key 查询本人权限"
// @Failure 500 {object} ErrorResponse "权限查询失败"
// @Security Bearer
// @Router /me/access-summary [get]
func (h *IAMHandler) MyAccessSummary(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	data, err := h.iamService.MyAccessSummary(c.Request.Context())
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

// @Summary 查看本人可见知识库的权限及来源
// @Tags 角色与授权
// @Description 仅限本人网页登录会话。先合并各来源的有效权限，再按条件筛选和分页。筛选角色或来源后，匹配的知识库仍返回全部有效来源。结果按创建时间和知识库 ID 降序排列。
// @Produce json
// @Param page query int false "页码" default(1) minimum(1)
// @Param page_size query int false "每页条数" default(20) minimum(1) maximum(100)
// @Param keyword query string false "知识库名称子串，忽略大小写和首尾空白"
// @Param level query string false "合并后的权限等级，依次为只读、读写、管理、所有、自定义" Enums(read,write,manage,full,custom)
// @Param source query string false "授权来源。assigned 匹配含角色授权、用户直接授权或所有者身份的知识库" Enums(role,direct,owner,all_users,system_admin,assigned)
// @Param role_id query string false "对该库有实际授权的本人角色 ID。source 须为空、role 或 assigned。无匹配时返回空列表"
// @Success 200 {object} DataResponse{data=interfaces.MyKBPage}
// @Header 200 {string} Cache-Control "no-store"
// @Failure 400 {object} ErrorResponse "分页参数或筛选条件无效，或角色与来源条件冲突"
// @Failure 401 {object} AuthErrorResponse "未登录或凭据无效"
// @Failure 403 {object} AuthErrorResponse "不允许通过 API Key 查询本人权限"
// @Failure 500 {object} ErrorResponse "权限查询失败"
// @Security Bearer
// @Router /me/knowledge-base-permissions [get]
func (h *IAMHandler) ListMyKBPermissions(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var f interfaces.MyKBFilter
	if err := c.ShouldBindQuery(&f); err != nil {
		c.Error(apperrors.NewBadRequestError("invalid permission filters"))
		return
	}
	data, err := h.iamService.ListMyKBPermissions(c.Request.Context(), f)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

// @Summary 预览个人凭证权限
// @Tags 角色与授权
// @Produce json
// @Accept json
// @Param request body interfaces.CredentialScopePreviewRequest true "配置"
// @Success 200 {object} DataResponse{data=interfaces.CredentialScopePreview}
// @Security Bearer
// @Router /me/credential-scope/preview [post]
func (h *IAMHandler) PreviewMyCredentialScope(c *gin.Context) {
	var req interfaces.CredentialScopePreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	preview, err := h.iamService.PreviewMyCredentialScope(c.Request.Context(), req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": preview})
}

// @Summary 查询知识库授权
// @Tags 角色与授权
// @Produce json
// @Param id path string true "id"
// @Success 200 {object} DataResponse{data=interfaces.KBGrantsOverview}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/knowledge-bases/{id}/grants [get]
func (h *IAMHandler) ListKBGrants(c *gin.Context) {
	overview, err := h.iamService.ListKBGrants(c.Request.Context(), c.Param("id"))
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": overview})
}

type addKBOwnerRequest struct {
	UserID string `json:"user_id"`
}

// @Summary 添加知识库所有者
// @Tags 角色与授权
// @Produce json
// @Param id path string true "id"
// @Accept json
// @Param request body addKBOwnerRequest true "配置"
// @Success 200 {object} DataResponse{data=[]interfaces.KBOwnerView}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/knowledge-bases/{id}/owners [post]
func (h *IAMHandler) AddKBOwner(c *gin.Context) {
	var body addKBOwnerRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	owners, err := h.iamService.AddKBOwner(c.Request.Context(), c.Param("id"), body.UserID)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": owners})
}

// @Summary 移除知识库所有者
// @Tags 角色与授权
// @Produce json
// @Param id path string true "id"
// @Param user_id path string true "user_id"
// @Success 200 {object} DataResponse{data=[]interfaces.KBOwnerView}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/knowledge-bases/{id}/owners/{user_id} [delete]
func (h *IAMHandler) RemoveKBOwner(c *gin.Context) {
	owners, err := h.iamService.RemoveKBOwner(c.Request.Context(), c.Param("id"), c.Param("user_id"))
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": owners})
}

// @Summary 设置知识库角色授权
// @Tags 角色与授权
// @Produce json
// @Param id path string true "id"
// @Accept json
// @Param request body interfaces.UpsertKBRoleGrantRequest true "配置"
// @Success 200 {object} DataResponse{data=interfaces.KBRoleGrantView}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/knowledge-bases/{id}/role-grants [put]
func (h *IAMHandler) UpsertKBRoleGrant(c *gin.Context) {
	var req interfaces.UpsertKBRoleGrantRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	grant, err := h.iamService.UpsertKBRoleGrant(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": grant})
}

// @Summary 撤销知识库角色授权
// @Tags 角色与授权
// @Produce json
// @Param id path string true "id"
// @Param role_id path string true "role_id"
// @Success 200 {object} handler.SuccessResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/knowledge-bases/{id}/role-grants/{role_id} [delete]
func (h *IAMHandler) RevokeKBRoleGrant(c *gin.Context) {
	if err := h.iamService.RevokeKBRoleGrant(c.Request.Context(), c.Param("id"), c.Param("role_id")); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// @Summary 设置知识库用户授权
// @Tags 角色与授权
// @Produce json
// @Param id path string true "id"
// @Accept json
// @Param request body interfaces.UpsertKBUserGrantRequest true "配置"
// @Success 200 {object} DataResponse{data=interfaces.KBUserGrantView}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/knowledge-bases/{id}/user-grants [put]
func (h *IAMHandler) UpsertKBUserGrant(c *gin.Context) {
	var req interfaces.UpsertKBUserGrantRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError(err.Error()))
		return
	}
	grant, err := h.iamService.UpsertKBUserGrant(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": grant})
}

// @Summary 撤销知识库用户授权
// @Tags 角色与授权
// @Produce json
// @Param id path string true "id"
// @Param user_id path string true "user_id"
// @Success 200 {object} handler.SuccessResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/knowledge-bases/{id}/user-grants/{user_id} [delete]
func (h *IAMHandler) RevokeKBUserGrant(c *gin.Context) {
	if err := h.iamService.RevokeKBUserGrant(c.Request.Context(), c.Param("id"), c.Param("user_id")); err != nil {
		c.Error(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// @Summary 查询权限审计日志
// @Tags 角色与授权
// @Produce json
// @Param after_id query integer false "after_id"
// @Param limit query integer false "limit"
// @Param scope_type query string false "scope_type"
// @Param scope_id query string false "scope_id"
// @Param action query string false "action"
// @Param outcome query string false "outcome"
// @Param actor query string false "actor"
// @Success 200 {object} auditLogListResponse
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["manage_iam"]}
// @Router /iam/audit-log [get]
func (h *IAMHandler) ListIAMAuditLog(c *gin.Context) {
	ctx := c.Request.Context()
	allowed, err := access.CheckIAMAction(ctx, h.db, policy.IAMAuditRead)
	if err != nil {
		c.Error(apperrors.NewInternalServerError(err.Error()))
		return
	}
	if !allowed {
		c.Error(apperrors.NewForbiddenError("permission denied"))
		return
	}
	if h.auditService == nil {
		c.JSON(http.StatusOK, auditLogListResponse{Success: true, Data: []*types.AuditLog{}})
		return
	}
	afterID, limit := parseAuditCursor(c)
	scopeType := strings.TrimSpace(c.Query("scope_type"))
	if scopeType == "" {
		scopeType = "iam"
	}
	q := &interfaces.AuditLogQuery{
		AfterID:     afterID,
		Limit:       limit,
		Action:      types.AuditAction(c.Query("action")),
		Outcome:     types.AuditOutcome(c.Query("outcome")),
		ActorUserID: c.Query("actor"),
		ScopeType:   scopeType,
		ScopeID:     strings.TrimSpace(c.Query("scope_id")),
	}
	entries, err := h.auditService.List(ctx, q)
	if err != nil {
		c.Error(apperrors.NewInternalServerError(err.Error()))
		return
	}
	var nextCursor uint64
	if n := len(entries); n > 0 {
		nextCursor = entries[n-1].ID
	}
	c.JSON(http.StatusOK, auditLogListResponse{
		Success:    true,
		Data:       entries,
		NextCursor: nextCursor,
	})
}
