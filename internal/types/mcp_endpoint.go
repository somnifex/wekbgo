package types

import (
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type MCPEndpoint struct {
	ID string `json:"id"          gorm:"type:varchar(36);primaryKey"`

	Name        string `json:"name"        gorm:"type:varchar(255);not null;default:''"`
	Description string `json:"description" gorm:"type:text;not null;default:''"`
	Enabled     bool   `json:"enabled"     gorm:"not null"`
	HolderUserID        *string                       `json:"holder_user_id,omitempty" gorm:"type:varchar(36)"`
	ActionMode          CredentialActionMode          `json:"action_mode" gorm:"type:varchar(16);not null;default:inherit"`
	AllowedActions      StringArray                   `json:"allowed_actions,omitempty" gorm:"type:jsonb"`
	ExpiresAt           *time.Time                    `json:"expires_at,omitempty"`
	AuthorizationStatus CredentialAuthorizationStatus `json:"authorization_status" gorm:"type:varchar(24);not null;default:role_bound"`
	UserRoleIDs         []string                      `json:"user_role_ids,omitempty" gorm:"-"`
	// TokenHash is the SHA-256 hex digest of the bearer token. The plaintext
	// is shown once on create/rotate and never stored, mirroring
	// APIKey.KeyHash rather than the plaintext embed publish token.
	TokenHash string `json:"-" gorm:"type:varchar(64);not null;default:'';uniqueIndex:idx_mcp_endpoints_token_hash"`
	// TokenHint is the first few characters of the token so the UI can show
	// "mcp_ab12…" next to an endpoint without revealing the secret.
	TokenHint        string      `json:"token_hint" gorm:"type:varchar(16);not null;default:''"`
	KnowledgeBaseIDs StringArray `json:"knowledge_base_ids" gorm:"type:jsonb;not null;default:'[]'"`
	// Tools is the allowlist of MCP tool names this endpoint exposes. Names
	// must come from the MCP endpoint tool catalog; unknown names are dropped
	// on write.
	Tools              StringArray    `json:"tools" gorm:"type:jsonb;not null;default:'[]'"`
	DefaultAgentID     string         `json:"default_agent_id"      gorm:"type:varchar(36);not null;default:''"`
	RateLimitPerMinute int            `json:"rate_limit_per_minute" gorm:"not null;default:60"`
	LastUsedAt         *time.Time     `json:"last_used_at,omitempty"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	DeletedAt          gorm.DeletedAt `json:"deleted_at" gorm:"index"`
}

// TableName returns the storage table.
func (MCPEndpoint) TableName() string { return "mcp_endpoints" }

// DefaultMCPEndpointRateLimitPerMinute bounds tool calls per endpoint per
// minute when the row does not say otherwise.
const DefaultMCPEndpointRateLimitPerMinute = 60

const MCPEndpointTokenPrefix = "mcp_"

// BeforeCreate assigns the id and fills defaults before insert.
func (e *MCPEndpoint) BeforeCreate(_ *gorm.DB) error {
	if e.ID == "" {
		e.ID = uuid.New().String()
	}
	if e.RateLimitPerMinute <= 0 {
		e.RateLimitPerMinute = DefaultMCPEndpointRateLimitPerMinute
	}
	if e.KnowledgeBaseIDs == nil {
		e.KnowledgeBaseIDs = StringArray{}
	}
	if e.Tools == nil {
		e.Tools = StringArray{}
	}
	return nil
}

// HasTool reports whether the endpoint exposes the named tool.
func (e *MCPEndpoint) HasTool(name string) bool {
	if e == nil {
		return false
	}
	name = strings.TrimSpace(name)
	for _, t := range e.Tools {
		if t == name {
			return true
		}
	}
	return false
}

func (e *MCPEndpoint) RestrictsKnowledgeBases() bool {
	return e != nil && len(e.KnowledgeBaseIDs) > 0
}

func (e *MCPEndpoint) AllowsKnowledgeBase(kbID string) bool {
	if e == nil {
		return false
	}
	if len(e.KnowledgeBaseIDs) == 0 || strings.TrimSpace(kbID) == "" {
		return false
	}
	kbID = strings.TrimSpace(kbID)
	for _, id := range e.KnowledgeBaseIDs {
		if id == kbID {
			return true
		}
	}
	return false
}
