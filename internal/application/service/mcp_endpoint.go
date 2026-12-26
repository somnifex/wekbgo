package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
)

var (
	ErrMCPEndpointNotFound = errors.New("mcp endpoint not found")
	// ErrMCPEndpointDisabled is returned when an otherwise valid token targets
	// an endpoint that has been switched off.
	ErrMCPEndpointDisabled = errors.New("mcp endpoint disabled")
	// ErrMCPEndpointTokenInvalid is returned when the bearer token does not
	// resolve to the addressed endpoint.
	ErrMCPEndpointTokenInvalid = errors.New("mcp endpoint token invalid")
)

const (
	mcpEndpointTokenBytes    = 32
	mcpEndpointTokenHintLen  = 12
	mcpEndpointMaxNameLen    = 255
	mcpEndpointMaxRatePerMin = 6000
)

type mcpEndpointService struct {
	repo      interfaces.MCPEndpointRepository
	kbService interfaces.KnowledgeBaseService
	db        *gorm.DB
}

func NewMCPEndpointService(
	repo interfaces.MCPEndpointRepository,
	kbService interfaces.KnowledgeBaseService,
	db *gorm.DB,
) interfaces.MCPEndpointService {
	return &mcpEndpointService{
		repo:      repo,
		kbService: kbService,
		db:        db,
	}
}

func generateMCPEndpointToken() (string, error) {
	buf := make([]byte, mcpEndpointTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return types.MCPEndpointTokenPrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// HashMCPEndpointToken returns the storage digest of a plaintext token.
func HashMCPEndpointToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func mcpEndpointNameTooLong(name string) bool {
	return utf8.RuneCountInString(name) > mcpEndpointMaxNameLen
}

func mcpEndpointTokenHint(token string) string {
	if len(token) <= mcpEndpointTokenHintLen {
		return token
	}
	return token[:mcpEndpointTokenHintLen]
}

func (s *mcpEndpointService) Create(
	ctx context.Context, ep *types.MCPEndpoint,
) (*types.MCPEndpoint, string, error) {
	userID, err := requireWebUserID(ctx)
	if err != nil {
		return nil, "", err
	}
	if ep == nil {
		return nil, "", apperrors.NewBadRequestError("endpoint is required")
	}
	name := strings.TrimSpace(ep.Name)
	if name == "" {
		return nil, "", apperrors.NewBadRequestError("name is required")
	}
	if mcpEndpointNameTooLong(name) {
		return nil, "", apperrors.NewBadRequestError("name is too long")
	}
	tools := types.NormalizeMCPEndpointTools(ep.Tools)
	if len(tools) == 0 {
		return nil, "", apperrors.NewBadRequestError("at least one tool must be enabled")
	}
	cleanURIDs := normalizeStringList(ep.UserRoleIDs)
	if len(cleanURIDs) == 0 {
		return nil, "", apperrors.NewBadRequestError("at least one role assignment is required")
	}
	roleIDs, err := resolveActiveBindableUserRoles(ctx, s.db, userID, cleanURIDs)
	if err != nil {
		return nil, "", err
	}
	kbIDs, err := s.validateRoleGrantedKnowledgeBases(ctx, roleIDs, ep.KnowledgeBaseIDs)
	if err != nil {
		return nil, "", err
	}
	actionMode, allowedActions, err := normalizeCredentialActionFilter(ep.ActionMode, ep.AllowedActions, false)
	if err != nil {
		return nil, "", err
	}
	var expiresAt *time.Time
	if ep.ExpiresAt != nil {
		if !ep.ExpiresAt.After(time.Now()) {
			return nil, "", apperrors.NewBadRequestError("expiry must be in the future")
		}
		utc := ep.ExpiresAt.UTC()
		expiresAt = &utc
	}
	agentID, err := s.validateAgent(ctx, ep.DefaultAgentID)
	if err != nil {
		return nil, "", err
	}
	rate, err := normalizeMCPEndpointRate(ep.RateLimitPerMinute)
	if err != nil {
		return nil, "", err
	}
	token, err := generateMCPEndpointToken()
	if err != nil {
		return nil, "", err
	}
	holderID := userID
	row := &types.MCPEndpoint{
		Name:                name,
		Description:         strings.TrimSpace(ep.Description),
		Enabled:             ep.Enabled,
		HolderUserID:        &holderID,
		UserRoleIDs:         cleanURIDs,
		ActionMode:          actionMode,
		AllowedActions:      allowedActions,
		ExpiresAt:           expiresAt,
		AuthorizationStatus: types.CredentialRoleBound,
		TokenHash:           HashMCPEndpointToken(token),
		TokenHint:           mcpEndpointTokenHint(token),
		KnowledgeBaseIDs:    types.StringArray(kbIDs),
		Tools:               types.StringArray(tools),
		DefaultAgentID:      agentID,
		RateLimitPerMinute:  rate,
	}
	if err := s.repo.Create(ctx, row); err != nil {
		return nil, "", err
	}
	return row, token, nil
}

func (s *mcpEndpointService) Get(ctx context.Context, id string) (*types.MCPEndpoint, error) {
	return s.getOwned(ctx, id)
}

func (s *mcpEndpointService) List(ctx context.Context) ([]*types.MCPEndpoint, error) {
	userID, err := requireWebUserID(ctx)
	if err != nil {
		return nil, err
	}
	return s.repo.ListByHolder(ctx, userID)
}

func (s *mcpEndpointService) Update(
	ctx context.Context, id string, upd interfaces.MCPEndpointUpdate,
) (*types.MCPEndpoint, error) {
	userID, err := requireWebUserID(ctx)
	if err != nil {
		return nil, err
	}
	ep, err := s.getOwned(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(ep.KnowledgeBaseIDs) == 0 && upd.KnowledgeBaseIDs == nil {
		return nil, apperrors.NewBadRequestError("remove the inactive endpoint and create a new one")
	}
	if upd.Name != nil {
		name := strings.TrimSpace(*upd.Name)
		if name == "" {
			return nil, apperrors.NewBadRequestError("name is required")
		}
		if mcpEndpointNameTooLong(name) {
			return nil, apperrors.NewBadRequestError("name is too long")
		}
		ep.Name = name
	}
	if upd.Description != nil {
		ep.Description = strings.TrimSpace(*upd.Description)
	}
	if upd.Enabled != nil {
		ep.Enabled = *upd.Enabled
	}
	if upd.Tools != nil {
		tools := types.NormalizeMCPEndpointTools(*upd.Tools)
		if len(tools) == 0 {
			return nil, apperrors.NewBadRequestError("at least one tool must be enabled")
		}
		ep.Tools = types.StringArray(tools)
	}
	effectiveURIDs := ep.UserRoleIDs
	if upd.UserRoleIDs != nil {
		cleanURIDs := normalizeStringList(*upd.UserRoleIDs)
		if len(cleanURIDs) == 0 {
			return nil, apperrors.NewBadRequestError("at least one role assignment is required")
		}
		effectiveURIDs = cleanURIDs
		ep.UserRoleIDs = cleanURIDs
		ep.AuthorizationStatus = types.CredentialRoleBound
	}
	if upd.UserRoleIDs != nil || upd.KnowledgeBaseIDs != nil {
		roleIDs, err := resolveActiveBindableUserRoles(ctx, s.db, userID, effectiveURIDs)
		if err != nil {
			return nil, err
		}
		targetKBs := []string(ep.KnowledgeBaseIDs)
		if upd.KnowledgeBaseIDs != nil {
			targetKBs = *upd.KnowledgeBaseIDs
		}
		kbIDs, err := s.validateRoleGrantedKnowledgeBases(ctx, roleIDs, targetKBs)
		if err != nil {
			return nil, err
		}
		ep.KnowledgeBaseIDs = types.StringArray(kbIDs)
	}
	if upd.ActionMode != nil || upd.AllowedActions != nil {
		mode := ep.ActionMode
		if upd.ActionMode != nil {
			mode = *upd.ActionMode
		}
		actions := []string(ep.AllowedActions)
		if upd.AllowedActions != nil {
			actions = *upd.AllowedActions
		}
		actionMode, allowedActions, err := normalizeCredentialActionFilter(mode, actions, false)
		if err != nil {
			return nil, err
		}
		ep.ActionMode = actionMode
		ep.AllowedActions = allowedActions
	}
	if upd.ClearExpiresAt {
		ep.ExpiresAt = nil
	} else if upd.ExpiresAt != nil {
		if !upd.ExpiresAt.After(time.Now()) {
			return nil, apperrors.NewBadRequestError("expiry must be in the future")
		}
		utc := upd.ExpiresAt.UTC()
		ep.ExpiresAt = &utc
	}
	if upd.DefaultAgentID != nil {
		agentID, err := s.validateAgent(ctx, *upd.DefaultAgentID)
		if err != nil {
			return nil, err
		}
		ep.DefaultAgentID = agentID
	}
	if upd.RateLimitPerMinute != nil {
		rate, err := normalizeMCPEndpointRate(*upd.RateLimitPerMinute)
		if err != nil {
			return nil, err
		}
		ep.RateLimitPerMinute = rate
	}
	if ep.Enabled && len(types.NormalizeMCPEndpointTools(ep.Tools)) == 0 {
		return nil, apperrors.NewBadRequestError("at least one tool must be enabled")
	}
	if upd.UserRoleIDs == nil {
		ep.UserRoleIDs = nil
	}
	if err := s.repo.Update(ctx, ep); err != nil {
		return nil, err
	}
	if ep.UserRoleIDs == nil {
		ep.UserRoleIDs = effectiveURIDs
	}
	return ep, nil
}

func (s *mcpEndpointService) Delete(ctx context.Context, id string) error {
	ep, err := s.getOwned(ctx, id)
	if err != nil {
		return err
	}
	return s.repo.Delete(ctx, ep)
}

func (s *mcpEndpointService) RotateToken(
	ctx context.Context, id string,
) (*types.MCPEndpoint, string, error) {
	ep, err := s.getOwned(ctx, id)
	if err != nil {
		return nil, "", err
	}
	if len(ep.KnowledgeBaseIDs) == 0 {
		return nil, "", apperrors.NewBadRequestError("no knowledge bases selected")
	}
	token, err := generateMCPEndpointToken()
	if err != nil {
		return nil, "", err
	}
	ep.TokenHash = HashMCPEndpointToken(token)
	ep.TokenHint = mcpEndpointTokenHint(token)
	origRoles := ep.UserRoleIDs
	ep.UserRoleIDs = nil
	if err := s.repo.Update(ctx, ep); err != nil {
		return nil, "", err
	}
	ep.UserRoleIDs = origRoles
	return ep, token, nil
}

func canManageEndpoint(ctx context.Context, ep *types.MCPEndpoint) (bool, error) {
	userID, err := requireWebUserID(ctx)
	if err != nil || ep == nil || ep.HolderUserID == nil {
		return false, nil
	}
	return *ep.HolderUserID == userID, nil
}

func (s *mcpEndpointService) Authenticate(
	ctx context.Context, endpointID, token string,
) (*types.MCPEndpoint, error) {
	endpointID = strings.TrimSpace(endpointID)
	token = strings.TrimSpace(token)
	if endpointID == "" || token == "" || !strings.HasPrefix(token, types.MCPEndpointTokenPrefix) {
		return nil, ErrMCPEndpointTokenInvalid
	}
	ep, err := s.repo.GetByTokenHash(ctx, HashMCPEndpointToken(token))
	if err != nil {
		return nil, err
	}
	if ep == nil || subtle.ConstantTimeCompare([]byte(ep.ID), []byte(endpointID)) != 1 {
		return nil, ErrMCPEndpointTokenInvalid
	}
	if !ep.Enabled || len(ep.KnowledgeBaseIDs) == 0 || ep.AuthorizationStatus != types.CredentialRoleBound {
		return nil, ErrMCPEndpointDisabled
	}
	if ep.ExpiresAt != nil && time.Now().UTC().After(ep.ExpiresAt.UTC()) {
		return nil, ErrMCPEndpointDisabled
	}
	return ep, nil
}

func (s *mcpEndpointService) getOwned(ctx context.Context, id string) (*types.MCPEndpoint, error) {
	ep, err := s.repo.GetByID(ctx, strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	allowed, err := canManageEndpoint(ctx, ep)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrMCPEndpointNotFound
	}
	return ep, nil
}

func (s *mcpEndpointService) validateRoleGrantedKnowledgeBases(
	ctx context.Context, roleIDs []string, ids []string,
) ([]string, error) {
	out := make([]string, 0, len(ids))
	seen := map[string]struct{}{}
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil, apperrors.NewBadRequestError("select at least one knowledge base")
	}
	if err := verifyKBsGrantedToRoles(ctx, s.db, roleIDs, types.StringArray(out)); err != nil {
		return nil, err
	}
	return out, nil
}

// validateAgent is a no-op in KB-only mode where CustomAgent is stripped.
func (s *mcpEndpointService) validateAgent(ctx context.Context, agentID string) (string, error) {
	return "", nil
}

func normalizeMCPEndpointRate(rate int) (int, error) {
	if rate == 0 {
		return types.DefaultMCPEndpointRateLimitPerMinute, nil
	}
	if rate < 0 || rate > mcpEndpointMaxRatePerMin {
		return 0, apperrors.NewBadRequestError("rate_limit_per_minute is out of range")
	}
	return rate, nil
}