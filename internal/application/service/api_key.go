package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"gorm.io/gorm"
	apprepo "github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

// apiKeyLastUsedMinInterval bounds how often we persist last_used_at per key.
// The UI only needs minute-level freshness; throttling avoids a DB write on
// every authenticated request under high QPS.
const apiKeyLastUsedMinInterval = time.Minute

type apiKeyService struct {
	repo          interfaces.APIKeyRepository
	db            *gorm.DB
	lastUsedTouch sync.Map // key ID (uint64) -> time.Time of last persisted touch
}

func NewAPIKeyService(repo interfaces.APIKeyRepository, db *gorm.DB) interfaces.APIKeyService {
	return &apiKeyService{repo: repo, db: db}
}

func (s *apiKeyService) CreateAPIKey(
	ctx context.Context, req interfaces.APIKeyCreateRequest,
) (*interfaces.APIKeyCreateResult, error) {
	scopeType := types.NormalizeAPIKeyScopeType(req.ScopeType)
	capabilities := types.NormalizeAPIKeyCapabilities(types.StringArray(req.Capabilities))
	if !types.ValidKeyCapabilities(scopeType, req.Capabilities) || (scopeType == types.APIKeyScopePlatform && len(req.KnowledgeBaseIDs) != 0) {
		return nil, apperrors.NewBadRequestError("API keys require at least one capability")
	}
	kbIDs := normalizeAPIKeyIDs(req.KnowledgeBaseIDs)
	if scopeType == types.APIKeyScopeApplication && needsKnowledgeBaseForCapabilities(capabilities) && len(kbIDs) == 0 {
		return nil, apperrors.NewBadRequestError("select a knowledge base")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, apperrors.NewBadRequestError("name is required")
	}
	token, err := generateAPIKeyToken()
	if err != nil {
		return nil, err
	}
	expiresAt := req.ExpiresAt
	if expiresAt != nil {
		if !expiresAt.After(time.Now()) {
			return nil, apperrors.NewBadRequestError("expiry must be in the future")
		}
		utc := expiresAt.UTC()
		expiresAt = &utc
	}
	actionMode, allowedActions, err := normalizeCredentialActionFilter(req.ActionMode, req.AllowedActions, true)
	if err != nil {
		return nil, err
	}
	var holderUserID, holderID *string
	holderType := req.HolderType
	if scopeType == types.APIKeyScopePlatform {
		holderType = types.HolderTypePlatform
	} else {
		if holderType == "" {
			holderType = types.HolderTypeUser
		}
		if uid := strings.TrimSpace(req.HolderUserID); uid != "" {
			holderUserID = &uid
		}
		if hid := strings.TrimSpace(req.HolderID); hid != "" {
			holderID = &hid
		} else if holderUserID != nil {
			hidCopy := *holderUserID
			holderID = &hidCopy
		}
	}
	key := &types.APIKey{
		ScopeType:           scopeType,
		HolderType:          holderType,
		HolderUserID:        holderUserID,
		HolderID:            holderID,
		ActionMode:          actionMode,
		AllowedActions:      allowedActions,
		AuthorizationStatus: types.CredentialRoleBound,
		UserRoleIDs:         normalizeStringList(req.UserRoleIDs),
		Name:                name,
		OwnerID:             strings.TrimSpace(req.OwnerID),
		KeyHash:             hashAPIKey(token),
		APIKey:              token,
		KnowledgeBaseIDs:    kbIDs,
		Capabilities:        capabilities,
		ExpiresAt:           expiresAt,
	}
	if err := s.repo.CreateAPIKey(ctx, key); err != nil {
		return nil, err
	}
	return &interfaces.APIKeyCreateResult{APIKey: key, Token: token}, nil
}

func (s *apiKeyService) AuthenticateAPIKey(ctx context.Context, token string) (*types.APIKey, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, apprepo.ErrAPIKeyNotFound
	}
	key, err := s.repo.GetAPIKeyByHash(ctx, hashAPIKey(token))
	if err != nil {
		return nil, err
	}
	if key == nil || key.RevokedAt != nil || !types.ValidKeyCapabilities(key.ScopeType, key.Capabilities) {
		return nil, apprepo.ErrAPIKeyNotFound
	}
	if !key.IsPlatform() && (key.AuthorizationStatus != types.CredentialRoleBound || (needsKnowledgeBaseForCapabilities(key.Capabilities) && len(normalizeAPIKeyIDs(key.KnowledgeBaseIDs)) == 0)) {
		return nil, apprepo.ErrAPIKeyNotFound
	}
	if key.ExpiresAt != nil && time.Now().UTC().After(key.ExpiresAt.UTC()) {
		return nil, apprepo.ErrAPIKeyNotFound
	}
	s.touchAPIKeyLastUsedAsync(key.ID)
	return key, nil
}

// touchAPIKeyLastUsedAsync persists last_used_at at most once per key per
// apiKeyLastUsedMinInterval. The write runs in a detached goroutine so auth
// latency is not tied to an UPDATE on the hot path.
func (s *apiKeyService) touchAPIKeyLastUsedAsync(keyID uint64) {
	now := time.Now().UTC()
	if v, ok := s.lastUsedTouch.Load(keyID); ok {
		if now.Sub(v.(time.Time)) < apiKeyLastUsedMinInterval {
			return
		}
	}
	s.lastUsedTouch.Store(keyID, now)
	go func(id uint64, at time.Time) {
		if err := s.repo.UpdateAPIKeyLastUsed(context.Background(), id, at); err != nil {
			logger.Warnf(context.Background(),
				"failed to update api key last_used_at (id=%d): %v", id, err)
			s.lastUsedTouch.Delete(id)
		}
	}(keyID, now)
}

func (s *apiKeyService) ListAPIKeys(ctx context.Context) ([]*types.APIKey, error) {
	return s.repo.ListAPIKeys(ctx)
}

func (s *apiKeyService) ListMyAPIKeys(ctx context.Context) ([]*types.APIKey, error) {
	userID, err := requireWebUserID(ctx)
	if err != nil {
		return nil, err
	}
	return s.repo.ListAPIKeysByHolder(ctx, userID)
}

func (s *apiKeyService) CreateMyAPIKey(ctx context.Context, req interfaces.APIKeyCreateRequest) (*interfaces.APIKeyCreateResult, error) {
	userID, err := requireWebUserID(ctx)
	if err != nil {
		return nil, err
	}
	cleanURIDs, err := s.validatePersonalCredentialBinding(ctx, userID, req.UserRoleIDs, req.KnowledgeBaseIDs, req.Capabilities, req.ActionMode, req.AllowedActions)
	if err != nil {
		return nil, err
	}
	req.ScopeType = types.APIKeyScopeApplication
	req.HolderType = types.HolderTypeUser
	req.HolderUserID = userID
	req.HolderID = userID
	req.OwnerID = userID
	req.UserRoleIDs = cleanURIDs
	return s.CreateAPIKey(ctx, req)
}

func (s *apiKeyService) UpdateMyAPIKey(ctx context.Context, req interfaces.APIKeyUpdateRequest) (*types.APIKey, error) {
	userID, err := requireWebUserID(ctx)
	if err != nil {
		return nil, err
	}
	existing, err := s.repo.GetAPIKeyByID(ctx, req.APIKeyID)
	if err != nil {
		return nil, apperrors.NewNotFoundError("API key not found")
	}
	if existing.ScopeType != types.APIKeyScopeApplication || existing.RevokedAt != nil ||
		existing.HolderType != types.HolderTypeUser || existing.HolderUserID == nil || *existing.HolderUserID != userID {
		return nil, apperrors.NewNotFoundError("API key not found")
	}
	cleanURIDs, err := s.validatePersonalCredentialBinding(ctx, userID, req.UserRoleIDs, req.KnowledgeBaseIDs, req.Capabilities, req.ActionMode, req.AllowedActions)
	if err != nil {
		return nil, err
	}
	req.HolderUserID = userID
	req.OwnerID = userID
	req.UserRoleIDs = cleanURIDs
	return s.UpdateAPIKey(ctx, req)
}

func (s *apiKeyService) RevokeMyAPIKey(ctx context.Context, id uint64) error {
	userID, err := requireWebUserID(ctx)
	if err != nil {
		return err
	}
	existing, err := s.repo.GetAPIKeyByID(ctx, id)
	if err != nil {
		return apperrors.NewNotFoundError("API key not found")
	}
	if existing.ScopeType != types.APIKeyScopeApplication || existing.RevokedAt != nil ||
		existing.HolderType != types.HolderTypeUser || existing.HolderUserID == nil || *existing.HolderUserID != userID {
		return apperrors.NewNotFoundError("API key not found")
	}
	return s.repo.RevokeAPIKey(ctx, id)
}

func (s *apiKeyService) ListPlatformAPIKeys(ctx context.Context) ([]*types.APIKey, error) {
	return s.repo.ListPlatformAPIKeys(ctx)
}

func (s *apiKeyService) UpdateAPIKey(
	ctx context.Context, req interfaces.APIKeyUpdateRequest,
) (*types.APIKey, error) {
	if req.APIKeyID == 0 {
		return nil, apperrors.NewBadRequestError("api_key_id is required")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, apperrors.NewBadRequestError("name is required")
	}
	capabilities := types.NormalizeAPIKeyCapabilities(types.StringArray(req.Capabilities))
	if !types.ValidKeyCapabilities(types.APIKeyScopeApplication, req.Capabilities) {
		return nil, apperrors.NewBadRequestError("capabilities are required for scoped API keys")
	}
	kbIDs := normalizeAPIKeyIDs(req.KnowledgeBaseIDs)
	if needsKnowledgeBaseForCapabilities(capabilities) && len(kbIDs) == 0 {
		return nil, apperrors.NewBadRequestError("select a knowledge base")
	}
	expiresAt := req.ExpiresAt
	if expiresAt != nil {
		if !expiresAt.After(time.Now()) {
			return nil, apperrors.NewBadRequestError("expiry must be in the future")
		}
		utc := expiresAt.UTC()
		expiresAt = &utc
	}
	actionMode, allowedActions, err := normalizeCredentialActionFilter(req.ActionMode, req.AllowedActions, true)
	if err != nil {
		return nil, err
	}
	key := &types.APIKey{
		Name:             name,
		OwnerID:          strings.TrimSpace(req.OwnerID),
		KnowledgeBaseIDs: kbIDs,
		Capabilities:     capabilities,
		ActionMode:       actionMode,
		AllowedActions:   allowedActions,
		UserRoleIDs:      req.UserRoleIDs,
		ExpiresAt:        expiresAt,
	}
	return s.repo.UpdateAPIKey(ctx, req.APIKeyID, key)
}

func (s *apiKeyService) RevokeAPIKey(ctx context.Context, id uint64) error {
	return s.repo.RevokeAPIKey(ctx, id)
}

func (s *apiKeyService) RevokePlatformAPIKey(ctx context.Context, id uint64) error {
	return s.repo.RevokePlatformAPIKey(ctx, id)
}

func generateAPIKeyToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "sk-" + base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func hashAPIKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func normalizeAPIKeyIDs(in []string) types.StringArray {
	out := types.StringArray{}
	seen := map[string]struct{}{}
	for _, id := range in {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func requireWebUserID(ctx context.Context) (string, error) {
	if _, isKey := types.APIKeyScopeFromContext(ctx); isKey {
		return "", apperrors.NewForbiddenError("personal credentials can only be managed from a web session")
	}
	if types.PrincipalAuthSourceFromContext(ctx) != types.AuthSourceWeb {
		return "", apperrors.NewUnauthorizedError("unauthorized")
	}
	caller := types.CallerFromContext(ctx)
	if caller.UserID == "" {
		return "", apperrors.NewUnauthorizedError("unauthorized")
	}
	return caller.UserID, nil
}

func needsKnowledgeBaseForCapabilities(caps types.StringArray) bool {
	for _, c := range caps {
		if types.APIKeyCapability(c) != types.APIKeyCapabilityManageIAM {
			return true
		}
	}
	return false
}

func normalizeCredentialActionFilter(
	mode types.CredentialActionMode,
	rawActions []string,
	forAPIKey bool,
) (types.CredentialActionMode, types.StringArray, error) {
	if mode == "" {
		mode = types.ActionModeInherit
	}
	switch mode {
	case types.ActionModeInherit:
		return types.ActionModeInherit, nil, nil
	case types.ActionModeRestricted:
		clean := normalizeStringList(rawActions)
		if len(clean) == 0 {
			return "", nil, apperrors.NewBadRequestError("allowed_actions is required when action_mode is restricted")
		}
		for _, a := range clean {
			def, ok := policy.LookupAction(policy.Action(a))
			if !ok || !def.Assignable {
				return "", nil, apperrors.NewBadRequestError("invalid action: " + a)
			}
			if forAPIKey && !def.APIKeyAllowed {
				return "", nil, apperrors.NewBadRequestError("action is not allowed for API keys: " + a)
			}
			if !forAPIKey && !def.MCPAllowed {
				return "", nil, apperrors.NewBadRequestError("action is not allowed for MCP endpoints: " + a)
			}
		}
		return types.ActionModeRestricted, types.StringArray(clean), nil
	default:
		return "", nil, apperrors.NewBadRequestError("invalid action_mode")
	}
}

func (s *apiKeyService) validatePersonalCredentialBinding(
	ctx context.Context,
	userID string,
	userRoleIDs []string,
	kbIDs []string,
	capabilities []string,
	actionMode types.CredentialActionMode,
	allowedActions []string,
) ([]string, error) {
	if s.db == nil {
		return nil, apperrors.NewInternalServerError("database handle is required")
	}
	cleanURIDs := normalizeStringList(userRoleIDs)
	if len(cleanURIDs) == 0 {
		return nil, apperrors.NewBadRequestError("at least one role assignment is required")
	}
	if !types.ValidKeyCapabilities(types.APIKeyScopeApplication, capabilities) {
		return nil, apperrors.NewBadRequestError("invalid application key capabilities")
	}
	roleIDs, err := resolveActiveBindableUserRoles(ctx, s.db, userID, cleanURIDs)
	if err != nil {
		return nil, err
	}
	normCaps := types.NormalizeAPIKeyCapabilities(types.StringArray(capabilities))
	normKBs := normalizeAPIKeyIDs(kbIDs)
	if needsKnowledgeBaseForCapabilities(normCaps) && len(normKBs) == 0 {
		return nil, apperrors.NewBadRequestError("select at least one knowledge base")
	}
	if len(normKBs) > 0 {
		if err := verifyKBsGrantedToRoles(ctx, s.db, roleIDs, normKBs); err != nil {
			return nil, err
		}
	}
	if _, _, err := normalizeCredentialActionFilter(actionMode, allowedActions, true); err != nil {
		return nil, err
	}
	return cleanURIDs, nil
}

func resolveActiveBindableUserRoles(ctx context.Context, db *gorm.DB, userID string, cleanURIDs []string) ([]string, error) {
	type row struct {
		ID        string     `gorm:"column:id"`
		RoleID    string     `gorm:"column:role_id"`
		StartsAt  *time.Time `gorm:"column:starts_at"`
		ExpiresAt *time.Time `gorm:"column:expires_at"`
	}
	var rows []row
	err := db.WithContext(ctx).Raw(`
		SELECT ur.id, ur.role_id, ur.starts_at, ur.expires_at
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id AND r.status = 'active' AND r.deleted_at IS NULL AND r.assignable_to_key = ?
		WHERE ur.user_id = ? AND ur.revoked_at IS NULL AND ur.id IN ?
	`, true, userID, cleanURIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	now := time.Now()
	validByUR := make(map[string]string, len(rows))
	for _, r := range rows {
		if r.StartsAt != nil && now.Before(*r.StartsAt) {
			continue
		}
		if r.ExpiresAt != nil && !now.Before(*r.ExpiresAt) {
			continue
		}
		validByUR[r.ID] = r.RoleID
	}
	if len(validByUR) != len(cleanURIDs) {
		return nil, apperrors.NewForbiddenError("one or more selected role assignments are inactive or not assignable to credentials")
	}
	roleIDs := make([]string, 0, len(validByUR))
	for _, roleID := range validByUR {
		if !slices.Contains(roleIDs, roleID) {
			roleIDs = append(roleIDs, roleID)
		}
	}
	return roleIDs, nil
}

func verifyKBsGrantedToRoles(ctx context.Context, db *gorm.DB, roleIDs []string, kbIDs types.StringArray) error {
	type grantRow struct {
		KBID      string     `gorm:"column:kb_id"`
		StartsAt  *time.Time `gorm:"column:starts_at"`
		ExpiresAt *time.Time `gorm:"column:expires_at"`
	}
	var rows []grantRow
	if err := db.WithContext(ctx).Raw(`
		SELECT krg.kb_id, krg.starts_at, krg.expires_at
		FROM kb_role_grants krg
		JOIN knowledge_bases kb ON kb.id = krg.kb_id AND kb.deleted_at IS NULL
		WHERE krg.role_id IN ?
	`, roleIDs).Scan(&rows).Error; err != nil {
		return err
	}
	now := time.Now()
	granted := make(map[string]struct{}, len(rows))
	for _, r := range rows {
		if r.StartsAt != nil && now.Before(*r.StartsAt) {
			continue
		}
		if r.ExpiresAt != nil && !now.Before(*r.ExpiresAt) {
			continue
		}
		granted[r.KBID] = struct{}{}
	}
	for _, id := range kbIDs {
		if _, ok := granted[id]; !ok {
			return apperrors.NewForbiddenError("knowledge base is not granted to the selected roles: " + id)
		}
	}
	return nil
}
