package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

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
	lastUsedTouch sync.Map // key ID (uint64) -> time.Time of last persisted touch
}

func NewAPIKeyService(repo interfaces.APIKeyRepository) interfaces.APIKeyService {
	return &apiKeyService{repo: repo}
}

func (s *apiKeyService) CreateAPIKey(
	ctx context.Context, req interfaces.APIKeyCreateRequest,
) (*interfaces.APIKeyCreateResult, error) {
	scopeType := types.NormalizeAPIKeyScopeType(req.ScopeType)
	if scopeType == types.APIKeyScopeApplication && len(normalizeAPIKeyIDs(req.KnowledgeBaseIDs)) == 0 {
		return nil, errors.New("select a knowledge base")
	}
	capabilities := types.NormalizeAPIKeyCapabilities(types.StringArray(req.Capabilities))
	if !types.ValidKeyCapabilities(scopeType, req.Capabilities) || (scopeType == types.APIKeyScopePlatform && len(req.KnowledgeBaseIDs) != 0) {
		return nil, errors.New("API keys require at least one capability")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errors.New("name is required")
	}
	token, err := generateAPIKeyToken()
	if err != nil {
		return nil, err
	}
	expiresAt := req.ExpiresAt
	if expiresAt != nil {
		if !expiresAt.After(time.Now()) {
			return nil, errors.New("expiry must be in the future")
		}
		utc := expiresAt.UTC()
		expiresAt = &utc
	}
	key := &types.APIKey{
		ScopeType: scopeType,
		Name:      name, OwnerID: strings.TrimSpace(req.OwnerID),
		KeyHash:          hashAPIKey(token),
		APIKey:           token,
		KnowledgeBaseIDs: normalizeAPIKeyIDs(req.KnowledgeBaseIDs),
		Capabilities:     capabilities,
		ExpiresAt:        expiresAt,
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
	if key == nil || key.RevokedAt != nil || !types.ValidKeyCapabilities(key.ScopeType, key.Capabilities) || (!key.IsPlatform() && len(normalizeAPIKeyIDs(key.KnowledgeBaseIDs)) == 0) {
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

func (s *apiKeyService) ListPlatformAPIKeys(ctx context.Context) ([]*types.APIKey, error) {
	return s.repo.ListPlatformAPIKeys(ctx)
}

func (s *apiKeyService) UpdateAPIKey(
	ctx context.Context, req interfaces.APIKeyUpdateRequest,
) (*types.APIKey, error) {
	if len(normalizeAPIKeyIDs(req.KnowledgeBaseIDs)) == 0 {
		return nil, errors.New("select a knowledge base")
	}
	if req.APIKeyID == 0 {
		return nil, errors.New("api_key_id is required")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errors.New("name is required")
	}
	capabilities := types.NormalizeAPIKeyCapabilities(types.StringArray(req.Capabilities))
	if !types.ValidKeyCapabilities(types.APIKeyScopeApplication, req.Capabilities) {
		return nil, errors.New("capabilities are required for scoped API keys")
	}
	expiresAt := req.ExpiresAt
	if expiresAt != nil {
		if !expiresAt.After(time.Now()) {
			return nil, errors.New("expiry must be in the future")
		}
		utc := expiresAt.UTC()
		expiresAt = &utc
	}
	key := &types.APIKey{
		Name: name, OwnerID: strings.TrimSpace(req.OwnerID),
		KnowledgeBaseIDs: normalizeAPIKeyIDs(req.KnowledgeBaseIDs),
		Capabilities:     capabilities,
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
