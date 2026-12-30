package types

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/utils"
	"gorm.io/gorm"
)

type APIKey struct {
	ID                  uint64                        `json:"id" gorm:"primaryKey;autoIncrement"`
	OwnerID             string                        `json:"owner_id,omitempty"`
	HolderUserID        *string                       `json:"holder_user_id,omitempty" gorm:"type:varchar(36)"`
	HolderType          CredentialHolderType          `json:"holder_type" gorm:"type:varchar(24);not null;default:user"`
	HolderID            *string                       `json:"holder_id,omitempty" gorm:"type:varchar(36)"`
	ActionMode          CredentialActionMode          `json:"action_mode" gorm:"type:varchar(16);not null;default:inherit"`
	AllowedActions      StringArray                   `json:"allowed_actions,omitempty" gorm:"type:jsonb"`
	AuthorizationStatus CredentialAuthorizationStatus `json:"authorization_status" gorm:"type:varchar(24);not null;default:role_bound"`
	ScopeType           APIKeyScopeType               `json:"scope_type" gorm:"type:varchar(16);not null;default:application;index"`
	Name                string                        `json:"name" gorm:"type:varchar(128);not null"`
	UserRoleIDs         []string                      `json:"user_role_ids,omitempty" gorm:"-"`
	KeyHash             string                        `json:"-" gorm:"type:varchar(64);not null;uniqueIndex"`
	APIKey              string                        `json:"-" gorm:"column:api_key;type:text;not null;default:''"`
	KnowledgeBaseIDs    StringArray                   `json:"knowledge_base_ids" gorm:"type:jsonb;not null;default:'[]'"`

	Capabilities StringArray `json:"capabilities" gorm:"type:jsonb;not null;default:'[]'"`
	LastUsedAt   *time.Time  `json:"last_used_at,omitempty"`
	ExpiresAt    *time.Time  `json:"expires_at,omitempty"`
	RevokedAt    *time.Time  `json:"revoked_at,omitempty" gorm:"index"`
	CreatedAt    time.Time   `json:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
}

type APIKeyScopeType string

const (
	APIKeyScopeApplication APIKeyScopeType = "application"
	APIKeyScopePlatform    APIKeyScopeType = "platform"
)

func NormalizeAPIKeyScopeType(scope APIKeyScopeType) APIKeyScopeType {
	switch APIKeyScopeType(strings.ToLower(strings.TrimSpace(string(scope)))) {
	case APIKeyScopePlatform:
		return APIKeyScopePlatform
	default:
		return APIKeyScopeApplication
	}
}

func (k *APIKey) IsPlatform() bool {
	return k != nil && NormalizeAPIKeyScopeType(k.ScopeType) == APIKeyScopePlatform
}

func (APIKey) TableName() string {
	return "api_keys"
}

type APIKeyCapability string

const (
	APIKeyCapabilityRetrieve APIKeyCapability = "retrieve"

	APIKeyCapabilityChat APIKeyCapability = "chat"

	APIKeyCapabilityReadAgents APIKeyCapability = "read_agents"

	APIKeyCapabilityIngest APIKeyCapability = "ingest"

	APIKeyCapabilityManageKnowledgeBases APIKeyCapability = "manage_kbs"

	APIKeyCapabilityManageIAM APIKeyCapability = "manage_iam"

	APIKeyCapabilityManageAgents APIKeyCapability = "manage_agents"

	APIKeyCapabilityMessageHistory APIKeyCapability = "message_history"

	APIKeyCapabilityManageModels APIKeyCapability = "manage_models"

	APIKeyCapabilityManageMCPServices APIKeyCapability = "manage_mcp_services"

	APIKeyCapabilityManageDataSources APIKeyCapability = "manage_datasources"

	APIKeyCapabilityManageChannels APIKeyCapability = "manage_channels"

	APIKeyCapabilityManageVectorStores APIKeyCapability = "manage_vector_stores"

	APIKeyCapabilityManageStorageBackends APIKeyCapability = "manage_storage_backends"

	APIKeyCapabilityManageWebSearch APIKeyCapability = "manage_web_search"

	APIKeyCapabilityRunEvaluations APIKeyCapability = "run_evaluations"

	APIKeyCapabilitySystemSettingsRead   APIKeyCapability = "system_settings_read"
	APIKeyCapabilitySystemSettingsManage APIKeyCapability = "system_settings_manage"
	APIKeyCapabilitySystemRuntimeRead    APIKeyCapability = "system_runtime_read"
	APIKeyCapabilitySystemRuntimeManage  APIKeyCapability = "system_runtime_manage"
	APIKeyCapabilitySystemAuditRead      APIKeyCapability = "system_audit_read"
)

func NormalizeAPIKeyCapability(c APIKeyCapability) APIKeyCapability {
	switch APIKeyCapability(strings.ToLower(strings.TrimSpace(string(c)))) {
	case APIKeyCapabilityRetrieve:
		return APIKeyCapabilityRetrieve
	case APIKeyCapabilityChat:
		return APIKeyCapabilityChat
	case APIKeyCapabilityReadAgents:
		return APIKeyCapabilityReadAgents
	case APIKeyCapabilityIngest:
		return APIKeyCapabilityIngest
	case APIKeyCapabilityManageKnowledgeBases:
		return APIKeyCapabilityManageKnowledgeBases
	case APIKeyCapabilityManageIAM:
		return APIKeyCapabilityManageIAM
	case APIKeyCapabilityManageAgents:
		return APIKeyCapabilityManageAgents
	case APIKeyCapabilityMessageHistory:
		return APIKeyCapabilityMessageHistory
	case APIKeyCapabilityManageModels:
		return APIKeyCapabilityManageModels
	case APIKeyCapabilityManageMCPServices:
		return APIKeyCapabilityManageMCPServices
	case APIKeyCapabilityManageDataSources:
		return APIKeyCapabilityManageDataSources
	case APIKeyCapabilityManageChannels:
		return APIKeyCapabilityManageChannels
	case APIKeyCapabilityManageVectorStores:
		return APIKeyCapabilityManageVectorStores
	case APIKeyCapabilityManageStorageBackends:
		return APIKeyCapabilityManageStorageBackends
	case APIKeyCapabilityManageWebSearch:
		return APIKeyCapabilityManageWebSearch
	case APIKeyCapabilityRunEvaluations:
		return APIKeyCapabilityRunEvaluations
	case APIKeyCapabilitySystemSettingsRead:
		return APIKeyCapabilitySystemSettingsRead
	case APIKeyCapabilitySystemSettingsManage:
		return APIKeyCapabilitySystemSettingsManage
	case APIKeyCapabilitySystemRuntimeRead:
		return APIKeyCapabilitySystemRuntimeRead
	case APIKeyCapabilitySystemRuntimeManage:
		return APIKeyCapabilitySystemRuntimeManage
	case APIKeyCapabilitySystemAuditRead:
		return APIKeyCapabilitySystemAuditRead
	default:
		return ""
	}
}

func NormalizeAPIKeyCapabilities(in StringArray) StringArray {
	out := make(StringArray, 0, len(in))
	seen := map[string]struct{}{}
	for _, item := range in {
		norm := NormalizeAPIKeyCapability(APIKeyCapability(item))
		if norm == "" {
			continue
		}
		s := string(norm)
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func (k *APIKey) BeforeSave(tx *gorm.DB) error {
	if key := utils.GetAESKey(); key != nil && k.APIKey != "" {
		encrypted, err := utils.EncryptAESGCM(k.APIKey, key)
		if err != nil {

			return fmt.Errorf("encrypt api_keys.api_key (id=%d): %w", k.ID, err)
		}
		tx.Statement.SetColumn("api_key", encrypted)
	}
	return nil
}

func (k *APIKey) AfterFind(tx *gorm.DB) error {
	decrypted, err := utils.DecryptStoredSecret(k.APIKey)
	if err != nil {
		return fmt.Errorf("decrypt api_keys.api_key (id=%d): %w", k.ID, err)
	}
	k.APIKey = decrypted
	return nil
}

type APIKeyScope struct {
	KeyID            uint64
	Name             string
	ScopeType        APIKeyScopeType
	HolderType       CredentialHolderType
	HolderID         string
	ActionMode       CredentialActionMode
	AllowedActions   StringArray
	KnowledgeBaseIDs StringArray
	Capabilities     StringArray
}

func WithAPIKeyScope(ctx context.Context, scope APIKeyScope) context.Context {
	return context.WithValue(ctx, APIKeyScopeContextKey, scope.Normalize())
}

func APIKeyScopeFromContext(ctx context.Context) (APIKeyScope, bool) {
	if ctx == nil {
		return APIKeyScope{}, false
	}
	scope, ok := ctx.Value(APIKeyScopeContextKey).(APIKeyScope)
	if !ok {
		return APIKeyScope{}, false
	}
	return scope.Normalize(), true
}

func (s APIKeyScope) Normalize() APIKeyScope {
	return APIKeyScope{
		KeyID:            s.KeyID,
		Name:             s.Name,
		ScopeType:        NormalizeAPIKeyScopeType(s.ScopeType),
		HolderType:       s.HolderType,
		HolderID:         strings.TrimSpace(s.HolderID),
		ActionMode:       s.ActionMode,
		AllowedActions:   normalizeIDArray(s.AllowedActions),
		KnowledgeBaseIDs: normalizeIDArray(s.KnowledgeBaseIDs),
		Capabilities:     NormalizeAPIKeyCapabilities(s.Capabilities),
	}
}

func (s APIKeyScope) IsPlatform() bool {
	return NormalizeAPIKeyScopeType(s.ScopeType) == APIKeyScopePlatform
}

func (s APIKeyScope) HasCapability(c APIKeyCapability) bool {
	c = NormalizeAPIKeyCapability(c)
	if c == "" {
		return false
	}
	for _, item := range NormalizeAPIKeyCapabilities(s.Capabilities) {
		if item == string(c) {
			return true
		}
	}
	return false
}

func (s APIKeyScope) AllowsKnowledgeBase(kbID string) bool {
	kbID = strings.TrimSpace(kbID)
	if kbID == "" {
		return false
	}
	s = s.Normalize()
	if s.IsPlatform() || len(s.KnowledgeBaseIDs) == 0 {
		return false
	}
	for _, allowed := range s.KnowledgeBaseIDs {
		if allowed == kbID {
			return true
		}
	}
	return false
}

func (s APIKeyScope) IsKnowledgeBaseRestricted() bool {
	return len(s.Normalize().KnowledgeBaseIDs) > 0
}

func (s APIKeyScope) AllowsKnowledgeBases(kbIDs []string) bool {
	s = s.Normalize()
	if s.IsPlatform() || len(s.KnowledgeBaseIDs) == 0 {
		return false
	}
	if len(kbIDs) == 0 {
		return false
	}
	for _, kbID := range kbIDs {
		if !s.AllowsKnowledgeBase(kbID) {
			return false
		}
	}
	return true
}

func normalizeIDArray(in StringArray) StringArray {
	out := make(StringArray, 0, len(in))
	seen := map[string]struct{}{}
	for _, item := range in {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func AuthorizeAPIKeyKnowledgeBases(ctx context.Context, kbIDs ...string) error {
	scope, ok := APIKeyScopeFromContext(ctx)
	if !ok {
		return nil
	}
	if !scope.AllowsKnowledgeBases(kbIDs) {
		return errors.NewForbiddenError("API key scope does not allow one or more knowledge bases")
	}
	return nil
}

func AuthorizeAPIKeyKnowledgeTargets(ctx context.Context, kbIDs, knowledgeIDs []string) error {
	scope, ok := APIKeyScopeFromContext(ctx)
	if !ok {
		return nil
	}
	if len(knowledgeIDs) > 0 {
		return errors.NewForbiddenError("API key scope does not allow knowledge_ids without a verified knowledge base")
	}
	if !scope.AllowsKnowledgeBases(kbIDs) {
		return errors.NewForbiddenError("API key scope does not allow one or more knowledge bases")
	}
	return nil
}

func AuthorizeAPIKeyOptionalTagIDs(ctx context.Context, tagIDs []string) error {
	_, ok := APIKeyScopeFromContext(ctx)
	if !ok {
		return nil
	}
	if len(tagIDs) > 0 {
		return errors.NewForbiddenError("API key scope does not allow tag_ids without a verified knowledge base")
	}
	return nil
}

func FilterKnowledgeBasesForAPIKeyScope(
	ctx context.Context, requestedKBIDs, resolvedKBIDs []string,
) ([]string, error) {
	scope, ok := APIKeyScopeFromContext(ctx)
	if !ok {
		return resolvedKBIDs, nil
	}
	if len(requestedKBIDs) > 0 {
		if !scope.AllowsKnowledgeBases(requestedKBIDs) {
			return nil, errors.NewForbiddenError("API key scope does not allow one or more knowledge bases")
		}
	}
	allowed := make(map[string]struct{}, len(scope.KnowledgeBaseIDs))
	for _, id := range scope.KnowledgeBaseIDs {
		allowed[id] = struct{}{}
	}
	filtered := make([]string, 0, len(resolvedKBIDs))
	for _, id := range resolvedKBIDs {
		if _, ok := allowed[id]; ok {
			filtered = append(filtered, id)
		}
	}
	return filtered, nil
}

// IdentityMapping binds signed external subjects to local accounts for one application key.
type IdentityMapping struct {
	Secret string            `json:"secret"`
	Users  map[string]string `json:"users"`
}

func IdentityMappingKey(id uint64) string { return fmt.Sprintf("integrations.identity.%d", id) }

// ValidKeyCapabilities 限定可签发的密钥能力。MCP 工具在端点认证时独立解析。
func ValidKeyCapabilities(kind APIKeyScopeType, values []string) bool {
	if len(values) == 0 || len(NormalizeAPIKeyCapabilities(values)) != len(values) {
		return false
	}
	for _, v := range values {
		switch APIKeyCapability(v) {
		case APIKeyCapabilityRunEvaluations, APIKeyCapabilityRetrieve, APIKeyCapabilityIngest, APIKeyCapabilityManageKnowledgeBases, APIKeyCapabilityManageDataSources, APIKeyCapabilityManageIAM:
			if kind != APIKeyScopeApplication {
				return false
			}
		case APIKeyCapabilityManageModels, APIKeyCapabilityManageVectorStores, APIKeyCapabilityManageStorageBackends, APIKeyCapabilitySystemSettingsRead, APIKeyCapabilitySystemSettingsManage, APIKeyCapabilitySystemRuntimeRead, APIKeyCapabilitySystemRuntimeManage, APIKeyCapabilitySystemAuditRead:
			if kind != APIKeyScopePlatform {
				return false
			}
		default:
			return false
		}
	}
	return true
}
