package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/service"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	secutils "github.com/somnifex/wekbgo/internal/utils"
)

type MCPEndpointHandler struct {
	svc interfaces.MCPEndpointService
}

// NewMCPEndpointHandler creates the MCP endpoint management handler.
func NewMCPEndpointHandler(svc interfaces.MCPEndpointService) *MCPEndpointHandler {
	return &MCPEndpointHandler{svc: svc}
}

type mcpEndpointRequest struct {
	Name               *string   `json:"name"`
	Description        *string   `json:"description"`
	Enabled            *bool     `json:"enabled"`
	UserRoleIDs        *[]string `json:"user_role_ids"`
	ActionMode         *types.CredentialActionMode `json:"action_mode"`
	AllowedActions     *[]string `json:"allowed_actions"`
	ExpiresAtUnix      *int64    `json:"expires_at_unix"`
	ClearExpiresAt     bool      `json:"clear_expires_at"`
	KnowledgeBaseIDs   *[]string `json:"knowledge_base_ids"`
	Tools              *[]string `json:"tools"`
	DefaultAgentID     *string   `json:"default_agent_id"`
	RateLimitPerMinute *int      `json:"rate_limit_per_minute"`
}

func stringValue(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// ListToolCatalog returns the tools an endpoint can expose, grouped.
//
// @Summary      获取 MCP 端点工具目录
// @Tags MCP 端点
// @Description  返回MCP 端点可勾选的工具清单、分组和默认勾选项
// @Produce      json
// @Success      200  {object}  DataResponse{data=mcpToolCatalogView}  "工具目录"
// @Security Bearer
// @Router       /mcp-endpoints/tools [get]
func (h *MCPEndpointHandler) ListToolCatalog(c *gin.Context) {
	groups := types.MCPEndpointToolGroups()
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"groups":        groups,
			"tools":         types.MCPEndpointToolCatalog(),
			"default_tools": types.DefaultMCPEndpointTools(),
		},
	})
}

// CreateMCPEndpoint creates an endpoint and returns it with the one-time token.
//
// @Summary      创建 MCP 端点
// @Tags MCP 端点
// @Description  发布一个 MCP 端点，响应中的 token 只返回一次
// @Accept       json
// @Produce      json
// @Param        request  body      mcpEndpointRequest  true  "端点配置：name、description、enabled、knowledge_base_ids、tools 等"
// @Success      201      {object}  DataResponse{data=mcpEndpointView}  "创建的端点，含一次性 token"
// @Failure      400      {object}  map[string]interface{}  "请求参数错误"
// @Security Bearer
// @Router       /mcp-endpoints [post]
func (h *MCPEndpointHandler) CreateMCPEndpoint(c *gin.Context) {

	var req mcpEndpointRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	tools := types.DefaultMCPEndpointTools()
	if req.Tools != nil {
		tools = *req.Tools
	}
	var kbIDs []string
	if req.KnowledgeBaseIDs != nil {
		kbIDs = *req.KnowledgeBaseIDs
	}
	rate := 0
	if req.RateLimitPerMinute != nil {
		rate = *req.RateLimitPerMinute
	}
	var userRoleIDs []string
	if req.UserRoleIDs != nil {
		userRoleIDs = *req.UserRoleIDs
	}
	var actionMode types.CredentialActionMode
	if req.ActionMode != nil {
		actionMode = *req.ActionMode
	}
	var allowedActions []string
	if req.AllowedActions != nil {
		allowedActions = *req.AllowedActions
	}
	var expiresAt *time.Time
	if req.ExpiresAtUnix != nil {
		t := time.Unix(*req.ExpiresAtUnix, 0).UTC()
		expiresAt = &t
	}
	ep, token, err := h.svc.Create(c.Request.Context(), &types.MCPEndpoint{
		Name:               stringValue(req.Name),
		Description:        stringValue(req.Description),
		Enabled:            enabled,
		UserRoleIDs:        userRoleIDs,
		ActionMode:         actionMode,
		AllowedActions:     types.StringArray(allowedActions),
		ExpiresAt:          expiresAt,
		KnowledgeBaseIDs:   types.StringArray(kbIDs),
		Tools:              types.StringArray(tools),
		DefaultAgentID:     stringValue(req.DefaultAgentID),
		RateLimitPerMinute: rate,
	})
	if err != nil {
		writeMCPEndpointMgmtError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": mcpEndpointResponse(ep, token)})
}

// ListMCPEndpoints lists MCP endpoints without tokens.
//
// @Summary      获取 MCP 端点列表
// @Tags MCP 端点
// @Produce      json
// @Success      200  {object}  DataResponse{data=[]mcpEndpointView}  "端点列表"
// @Security Bearer
// @Router       /mcp-endpoints [get]
func (h *MCPEndpointHandler) ListMCPEndpoints(c *gin.Context) {

	rows, err := h.svc.List(c.Request.Context())
	if err != nil {
		writeMCPEndpointMgmtError(c, err)
		return
	}
	out := make([]gin.H, 0, len(rows))
	for _, ep := range rows {
		out = append(out, mcpEndpointResponse(ep, ""))
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": out})
}

// GetMCPEndpoint returns one endpoint.
//
// @Summary      获取 MCP 端点详情
// @Tags MCP 端点
// @Produce      json
// @Param        endpoint_id  path      string  true  "端点 ID"
// @Success      200          {object}  DataResponse{data=mcpEndpointView}  "端点详情"
// @Failure      404          {object}  map[string]interface{}  "端点不存在"
// @Security Bearer
// @Router       /mcp-endpoints/{endpoint_id} [get]
func (h *MCPEndpointHandler) GetMCPEndpoint(c *gin.Context) {

	id := secutils.SanitizeForLog(c.Param("endpoint_id"))
	ep, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		writeMCPEndpointMgmtError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": mcpEndpointResponse(ep, "")})
}

// UpdateMCPEndpoint applies a partial update; omitted fields are kept.
//
// @Summary      更新 MCP 端点
// @Tags MCP 端点
// @Accept       json
// @Produce      json
// @Param        endpoint_id  path      string  true  "端点 ID"
// @Param        request      body      mcpEndpointRequest  true  "要更新的字段，未提供的字段保持不变"
// @Success      200          {object}  DataResponse{data=mcpEndpointView}  "更新后的端点"
// @Failure      400          {object}  map[string]interface{}  "请求参数错误"
// @Failure      409          {object}  map[string]interface{}  "端点已变更，请刷新后重试"
// @Failure      404          {object}  map[string]interface{}  "端点不存在"
// @Security Bearer
// @Router       /mcp-endpoints/{endpoint_id} [put]
func (h *MCPEndpointHandler) UpdateMCPEndpoint(c *gin.Context) {

	id := secutils.SanitizeForLog(c.Param("endpoint_id"))
	var req mcpEndpointRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var expiresAt *time.Time
	if req.ExpiresAtUnix != nil {
		t := time.Unix(*req.ExpiresAtUnix, 0).UTC()
		expiresAt = &t
	}
	ep, err := h.svc.Update(c.Request.Context(), id, interfaces.MCPEndpointUpdate{
		Name:               req.Name,
		Description:        req.Description,
		Enabled:            req.Enabled,
		UserRoleIDs:        req.UserRoleIDs,
		ActionMode:         req.ActionMode,
		AllowedActions:     req.AllowedActions,
		ExpiresAt:          expiresAt,
		ClearExpiresAt:     req.ClearExpiresAt,
		KnowledgeBaseIDs:   req.KnowledgeBaseIDs,
		Tools:              req.Tools,
		DefaultAgentID:     req.DefaultAgentID,
		RateLimitPerMinute: req.RateLimitPerMinute,
	})
	if err != nil {
		writeMCPEndpointMgmtError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": mcpEndpointResponse(ep, "")})
}

// DeleteMCPEndpoint soft-deletes an endpoint; connected clients lose access.
//
// @Summary      删除 MCP 端点
// @Tags MCP 端点
// @Produce      json
// @Param        endpoint_id  path      string  true  "端点 ID"
// @Success      200          {object}  handler.SuccessResponse  "删除成功"
// @Failure      409          {object}  map[string]interface{}  "端点已变更，请刷新后重试"
// @Failure      404          {object}  map[string]interface{}  "端点不存在"
// @Security Bearer
// @Router       /mcp-endpoints/{endpoint_id} [delete]
func (h *MCPEndpointHandler) DeleteMCPEndpoint(c *gin.Context) {

	id := secutils.SanitizeForLog(c.Param("endpoint_id"))
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		writeMCPEndpointMgmtError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// RotateMCPEndpointToken issues a fresh token and returns it once.
//
// @Summary      轮换 MCP 端点令牌
// @Tags MCP 端点
// @Description  生成新令牌并立即作废旧令牌，响应中的 token 只返回一次
// @Produce      json
// @Param        endpoint_id  path      string  true  "端点 ID"
// @Success      200          {object}  DataResponse{data=mcpEndpointView}  "含新 token 的端点"
// @Failure      409          {object}  map[string]interface{}  "端点已变更，请刷新后重试"
// @Failure      404          {object}  map[string]interface{}  "端点不存在"
// @Security Bearer
// @Router       /mcp-endpoints/{endpoint_id}/rotate-token [post]
func (h *MCPEndpointHandler) RotateMCPEndpointToken(c *gin.Context) {

	id := secutils.SanitizeForLog(c.Param("endpoint_id"))
	ep, token, err := h.svc.RotateToken(c.Request.Context(), id)
	if err != nil {
		writeMCPEndpointMgmtError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": mcpEndpointResponse(ep, token)})
}

// MCPEndpointPath is the public path prefix the MCP server is mounted on.
const MCPEndpointPath = "/mcp/"

func mcpEndpointResponse(ep *types.MCPEndpoint, token string) gin.H {
	row := gin.H{
		"id": ep.ID,

		"name":                  ep.Name,
		"description":           ep.Description,
		"enabled":               ep.Enabled,
		"holder_user_id":        ep.HolderUserID,
		"user_role_ids":         ep.UserRoleIDs,
		"action_mode":           ep.ActionMode,
		"allowed_actions":       []string(ep.AllowedActions),
		"authorization_status":  ep.AuthorizationStatus,
		"expires_at":            ep.ExpiresAt,
		"token_hint":            ep.TokenHint,
		"knowledge_base_ids":    []string(ep.KnowledgeBaseIDs),
		"tools":                 []string(ep.Tools),
		"default_agent_id":      ep.DefaultAgentID,
		"rate_limit_per_minute": ep.RateLimitPerMinute,
		"path":                  MCPEndpointPath + ep.ID,
		"last_used_at":          ep.LastUsedAt,
		"created_at":            ep.CreatedAt,
		"updated_at":            ep.UpdatedAt,
	}
	if strings.TrimSpace(token) != "" {
		row["token"] = token
	}
	return row
}

func writeMCPEndpointMgmtError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrMCPEndpointNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "mcp endpoint not found"})
	default:
		var appErr *apperrors.AppError
		if errors.As(err, &appErr) {
			switch appErr.Code {
			case apperrors.ErrConflict:
				c.JSON(http.StatusConflict, gin.H{"error": appErr.Message})
				return
			case apperrors.ErrForbidden:
				c.JSON(http.StatusForbidden, gin.H{"error": appErr.Message})
				return
			case apperrors.ErrNotFound:
				c.JSON(http.StatusNotFound, gin.H{"error": appErr.Message})
				return
			case apperrors.ErrBadRequest, apperrors.ErrValidation:
				c.JSON(http.StatusBadRequest, gin.H{"error": appErr.Message})
				return
			}
		}
		logger.Error(c.Request.Context(), "mcp endpoint management failed", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "operation failed"})
	}
}
