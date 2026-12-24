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
	"unicode/utf8"

	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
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
}

func NewMCPEndpointService(
	repo interfaces.MCPEndpointRepository,
	kbService interfaces.KnowledgeBaseService,

) interfaces.MCPEndpointService {
	return &mcpEndpointService{
		repo:      repo,
		kbService: kbService,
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

// mcpEndpointNameTooLong reports whether the name is longer than the column
// that stores it. The limit is counted in characters, not bytes, because
// mcpEndpointMaxNameLen mirrors a varchar(255) column: counting bytes rejected
// a Chinese name at 86 characters, which the column would have accepted.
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
	if !isEndpointAdmin(ctx) {
		return nil, "", access.ErrForbidden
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
	kbIDs, err := s.validateKnowledgeBases(ctx, ep.KnowledgeBaseIDs)
	if err != nil {
		return nil, "", err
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
	row := &types.MCPEndpoint{

		Name:               name,
		Description:        strings.TrimSpace(ep.Description),
		Enabled:            ep.Enabled,
		TokenHash:          HashMCPEndpointToken(token),
		TokenHint:          mcpEndpointTokenHint(token),
		KnowledgeBaseIDs:   types.StringArray(kbIDs),
		Tools:              types.StringArray(tools),
		DefaultAgentID:     agentID,
		RateLimitPerMinute: rate,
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
	if !isEndpointAdmin(ctx) {
		return nil, access.ErrForbidden
	}
	rows, err := s.repo.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	visible := make([]*types.MCPEndpoint, 0, len(rows))
	for _, ep := range rows {
		allowed, err := canManageEndpoint(ctx, ep)
		if err != nil {
			return nil, err
		}
		if allowed {
			visible = append(visible, ep)
		}
	}
	return visible, nil
}

func (s *mcpEndpointService) Update(
	ctx context.Context, id string, upd interfaces.MCPEndpointUpdate,
) (*types.MCPEndpoint, error) {
	ep, err := s.getOwned(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(ep.KnowledgeBaseIDs) == 0 {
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
	if upd.KnowledgeBaseIDs != nil {
		kbIDs, err := s.validateKnowledgeBases(ctx, *upd.KnowledgeBaseIDs)
		if err != nil {
			return nil, err
		}
		ep.KnowledgeBaseIDs = types.StringArray(kbIDs)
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
	if err := s.repo.Update(ctx, ep); err != nil {
		return nil, err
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
	if err := s.repo.Update(ctx, ep); err != nil {
		return nil, "", err
	}
	return ep, token, nil
}

func isEndpointAdmin(ctx context.Context) bool {
	_, machine := types.APIKeyScopeFromContext(ctx)
	return !machine && types.IsSystemAdminFromContext(ctx) && types.PrincipalAuthSourceFromContext(ctx) == types.AuthSourceWeb
}

// An empty scope can only be inspected and removed after its last target disappears.
func canManageEndpoint(ctx context.Context, ep *types.MCPEndpoint) (bool, error) {
	if ep == nil || !isEndpointAdmin(ctx) {
		return false, nil
	}
	for _, id := range ep.KnowledgeBaseIDs {
		if ok, err := access.CheckPolicy(ctx, id, policy.KBKeyManage); err != nil || !ok {
			return false, err
		}
	}
	return len(ep.KnowledgeBaseIDs) > 0 || !ep.Enabled, nil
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
	// Compare the addressed endpoint id in constant time so a token for one
	// endpoint cannot be probed against another by timing.
	if ep == nil || subtle.ConstantTimeCompare([]byte(ep.ID), []byte(endpointID)) != 1 {
		return nil, ErrMCPEndpointTokenInvalid
	}
	if !ep.Enabled || len(ep.KnowledgeBaseIDs) == 0 {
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

func (s *mcpEndpointService) validateKnowledgeBases(
	ctx context.Context, ids []string,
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
		kb, err := s.kbService.GetKnowledgeBaseByIDOnly(ctx, id)
		if err != nil || kb == nil {
			return nil, apperrors.NewNotFoundError("knowledge base not found: " + id)
		}
		if ok, err := access.CheckPolicy(ctx, kb.ID, policy.KBKeyManage); err != nil || !ok {
			return nil, apperrors.NewNotFoundError("knowledge base not found: " + id)
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil, apperrors.NewBadRequestError("select at least one knowledge base")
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
