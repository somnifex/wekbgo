package handler

import (
	"context"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

type apiKeyCreateRequest struct {
	OwnerID          string   `json:"owner_id"`
	Name             string   `json:"name"`
	KnowledgeBaseIDs []string `json:"knowledge_base_ids"`
	Capabilities     []string `json:"capabilities"`
	ExpiresAt        *int64   `json:"expires_at_unix"`
}
type apiKeyResponse struct {
	OwnerID          string                `json:"owner_id"`
	ID               uint64                `json:"id"`
	ScopeType        types.APIKeyScopeType `json:"scope_type"`
	Name             string                `json:"name"`
	APIKey           string                `json:"api_key"`
	KnowledgeBaseIDs types.StringArray     `json:"knowledge_base_ids"`
	Capabilities     types.StringArray     `json:"capabilities"`
	LastUsedAt       *time.Time            `json:"last_used_at,omitempty"`
	ExpiresAt        *time.Time            `json:"expires_at,omitempty"`
	CreatedAt        time.Time             `json:"created_at"`
}

type apiKeyCreateResponse struct {
	apiKeyResponse
	Token string `json:"token"`
}

// ListAPIKeys godoc
// @Summary 列出可管理的应用密钥
// @Tags System
// @Security Bearer
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api-keys [get]
func (h *SystemHandler) ListAPIKeys(c *gin.Context) {
	ctx := c.Request.Context()
	keys, err := h.apiKeySvc.ListAPIKeys(ctx)
	if err != nil {
		c.Error(errors.NewInternalServerError("Failed to list API keys").WithDetails(err.Error()))
		return
	}
	resp := make([]apiKeyResponse, 0, len(keys))
	for _, key := range keys {
		if canManageKey(ctx, key.KnowledgeBaseIDs) {
			resp = append(resp, apiKeyForResponse(key))
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": resp})
}

// CreateAPIKey godoc
// @Summary 创建应用密钥，仅本次返回明文
// @Tags System
// @Security Bearer
// @Produce json
// @Accept json
// @Param request body apiKeyCreateRequest true "配置"
// @Success 201 {object} map[string]interface{}
// @Router /api-keys [post]
func (h *SystemHandler) CreateAPIKey(c *gin.Context) {
	ctx := c.Request.Context()
	var req apiKeyCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(errors.NewValidationError("Invalid request data").WithDetails(err.Error()))
		return
	}
	if err := validateAPIKeyRequest(ctx, h.kbService, req); err != nil {
		c.Error(err)
		return
	}
	if !h.validateKeyOwner(c, req) {
		return
	}
	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		t := time.Unix(*req.ExpiresAt, 0).UTC()
		if !t.After(time.Now().UTC()) {
			c.Error(errors.NewValidationError("expires_at_unix must be in the future"))
			return
		}
		expiresAt = &t
	}
	result, err := h.apiKeySvc.CreateAPIKey(ctx, interfaces.APIKeyCreateRequest{
		OwnerID:          req.OwnerID,
		Name:             req.Name,
		KnowledgeBaseIDs: req.KnowledgeBaseIDs,
		Capabilities:     req.Capabilities,
		ExpiresAt:        expiresAt,
	})
	if err != nil {
		c.Error(errors.NewInternalServerError("Failed to create API key").WithDetails(err.Error()))
		return
	}
	h.emitAPIKeyAudit(ctx, types.AuditActionSystemAPIKeyCreated, result.APIKey)
	c.JSON(http.StatusCreated, gin.H{
		"success": true,
		"data": apiKeyCreateResponse{
			apiKeyResponse: apiKeyForResponse(result.APIKey),
			Token:          result.Token,
		},
	})
}

// UpdateAPIKey godoc
// @Summary 更新应用密钥及目标知识库
// @Tags System
// @Security Bearer
// @Produce json
// @Param key_id path integer true "密钥 ID"
// @Accept json
// @Param request body apiKeyCreateRequest true "配置"
// @Success 200 {object} map[string]interface{}
// @Router /api-keys/{key_id} [put]
func (h *SystemHandler) UpdateAPIKey(c *gin.Context) {
	ctx := c.Request.Context()
	keyID, err := strconv.ParseUint(c.Param("key_id"), 10, 64)
	if err != nil || keyID == 0 {
		c.Error(errors.NewBadRequestError("Invalid API key ID"))
		return
	}
	if !h.requireKeyAccess(c, keyID, true) {
		return
	}
	var req apiKeyCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(errors.NewValidationError("Invalid request data"))
		return
	}
	if appErr := validateAPIKeyRequest(ctx, h.kbService, req); appErr != nil {
		c.Error(appErr)
		return
	}
	if !h.validateKeyOwner(c, req) {
		return
	}
	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		t := time.Unix(*req.ExpiresAt, 0).UTC()
		expiresAt = &t
	}

	updated, err := h.apiKeySvc.UpdateAPIKey(ctx, interfaces.APIKeyUpdateRequest{
		OwnerID: req.OwnerID, APIKeyID: keyID, Name: req.Name,
		KnowledgeBaseIDs: req.KnowledgeBaseIDs, Capabilities: req.Capabilities, ExpiresAt: expiresAt,
	})
	if err != nil {
		c.Error(errors.NewNotFoundError("API key not found"))
		return
	}
	h.emitAPIKeyAudit(ctx, "system.api_key_updated", updated)
	c.JSON(http.StatusOK, gin.H{"success": true, "data": apiKeyForResponse(updated)})
}

// DeleteAPIKey godoc
// @Summary 撤销应用密钥
// @Tags System
// @Security Bearer
// @Produce json
// @Param key_id path integer true "密钥 ID"
// @Success 200 {object} map[string]interface{}
// @Router /api-keys/{key_id} [delete]
func (h *SystemHandler) DeleteAPIKey(c *gin.Context) {
	ctx := c.Request.Context()
	keyID, err := strconv.ParseUint(c.Param("key_id"), 10, 64)
	if err != nil || keyID == 0 {
		c.Error(errors.NewBadRequestError("Invalid API key ID"))
		return
	}
	if !h.requireKeyAccess(c, keyID, false) {
		return
	}
	if err := h.apiKeySvc.RevokeAPIKey(ctx, keyID); err != nil {
		c.Error(errors.NewNotFoundError("API key not found"))
		return
	}
	h.emitAPIKeyAudit(ctx, types.AuditActionSystemAPIKeyRevoked, &types.APIKey{ID: keyID})
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func apiKeyForResponse(key *types.APIKey) apiKeyResponse {
	if key == nil {
		return apiKeyResponse{}
	}
	return apiKeyResponse{
		ID:        key.ID,
		ScopeType: types.NormalizeAPIKeyScopeType(key.ScopeType),
		Name:      key.Name,
		OwnerID:   key.OwnerID, APIKey: maskManagedAPIKey(key.APIKey),
		KnowledgeBaseIDs: key.KnowledgeBaseIDs,
		Capabilities:     types.NormalizeAPIKeyCapabilities(key.Capabilities),
		LastUsedAt:       key.LastUsedAt,
		ExpiresAt:        key.ExpiresAt,
		CreatedAt:        key.CreatedAt,
	}
}

func validateAPIKeyRequest(
	ctx context.Context,
	kbService interfaces.KnowledgeBaseService,
	req apiKeyCreateRequest,
) *errors.AppError {
	if strings.TrimSpace(req.Name) == "" {
		return errors.NewValidationError("name is required")
	}
	if !types.ValidKeyCapabilities(types.APIKeyScopeApplication, req.Capabilities) {
		return errors.NewValidationError("invalid application key capabilities")
	}
	if req.ExpiresAt != nil && *req.ExpiresAt <= time.Now().Unix() {
		return errors.NewValidationError("expires_at_unix must be in the future")
	}
	if !canManageKey(ctx, req.KnowledgeBaseIDs) {
		return errors.NewForbiddenError("knowledge base key management permission required")
	}
	return validateAPIKeyKnowledgeBaseIDs(ctx, kbService, req.KnowledgeBaseIDs)
}
func validateAPIKeyKnowledgeBaseIDs(
	ctx context.Context,
	kbService interfaces.KnowledgeBaseService,
	knowledgeBaseIDs []string,
) *errors.AppError {
	if len(knowledgeBaseIDs) == 0 {
		return errors.NewValidationError("knowledge_base_ids is required")
	}
	return validateAPIKeyKnowledgeBaseIDsWithLookup(
		ctx, knowledgeBaseIDs, kbService.GetKnowledgeBaseByID,
	)
}
func validateAPIKeyKnowledgeBaseIDsWithLookup(
	ctx context.Context,
	knowledgeBaseIDs []string,
	lookup func(context.Context, string) (*types.KnowledgeBase, error),
) *errors.AppError {
	for _, kbID := range knowledgeBaseIDs {
		kbID = strings.TrimSpace(kbID)
		if kbID == "" {
			return errors.NewValidationError("invalid knowledge base id")
		}
		kb, err := lookup(ctx, kbID)
		if err != nil || kb == nil {
			return errors.NewValidationError("knowledge_base_ids contains an unknown knowledge base")
		}
		if kb.ID != kbID {
			return errors.NewValidationError("invalid knowledge base id")
		}
	}
	return nil
}

func canManageKey(ctx context.Context, ids []string) bool {
	for _, id := range ids {
		if ok, err := access.CheckPolicy(ctx, id, policy.KBKeyManage); err != nil || !ok {
			return false
		}
	}
	return len(ids) > 0
}
func (h *SystemHandler) requireKeyAccess(c *gin.Context, id uint64, active bool) bool {
	ctx := c.Request.Context()
	keys, err := h.apiKeySvc.ListAPIKeys(ctx)
	if err != nil {
		c.AbortWithStatus(500)
		return false
	}
	for _, key := range keys {
		if key.ID == id && key.RevokedAt == nil && (!active || key.ExpiresAt == nil || key.ExpiresAt.After(time.Now())) && canManageKey(ctx, key.KnowledgeBaseIDs) {
			return true
		}
	}
	c.AbortWithStatus(404)
	return false
}
func (h *SystemHandler) validateKeyOwner(c *gin.Context, req apiKeyCreateRequest) bool {
	if !(types.APIKeyScope{Capabilities: req.Capabilities}).HasCapability(types.APIKeyCapabilityManageKnowledgeBases) {
		return true
	}
	u, err := h.userSvc.GetUserByID(c.Request.Context(), strings.TrimSpace(req.OwnerID))
	if err != nil || u == nil || !u.IsActive {
		c.Error(errors.NewValidationError("active owner required"))
		return false
	}
	return true
}
