package types

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type RoleKind string

const (
	RoleKindBusiness RoleKind = "business"
	RoleKindIAM      RoleKind = "iam"
	RoleKindHybrid   RoleKind = "hybrid"
)

type RoleStatus string

const (
	RoleStatusActive   RoleStatus = "active"
	RoleStatusDisabled RoleStatus = "disabled"
)

type Role struct {
	ID              string         `json:"id" gorm:"type:varchar(36);primaryKey"`
	Code            string         `json:"code" gorm:"type:varchar(96);not null"`
	Name            string         `json:"name" gorm:"type:varchar(128);not null"`
	Description     string         `json:"description" gorm:"type:text;not null;default:''"`
	Kind            RoleKind       `json:"kind" gorm:"type:varchar(16);not null"`
	Status          RoleStatus     `json:"status" gorm:"type:varchar(16);not null;default:active"`
	AssignableToKey bool           `json:"assignable_to_key" gorm:"not null;default:false"`
	Revision        int64          `json:"revision" gorm:"not null;default:1"`
	CreatedBy       string         `json:"created_by,omitempty" gorm:"type:varchar(36)"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `json:"-" gorm:"index"`
}

func (Role) TableName() string { return "roles" }
func (r *Role) BeforeCreate(_ *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	if r.Status == "" {
		r.Status = RoleStatusActive
	}
	if r.Revision == 0 {
		r.Revision = 1
	}
	return nil
}

type RolePermission struct {
	RoleID    string    `json:"role_id" gorm:"type:varchar(36);primaryKey"`
	Action    string    `json:"action" gorm:"type:varchar(96);primaryKey"`
	Allowed   bool      `json:"allowed" gorm:"not null"`
	Delegable bool      `json:"delegable" gorm:"not null;default:false"`
	CreatedAt time.Time `json:"created_at"`
}

func (RolePermission) TableName() string { return "role_permissions" }

type UserRole struct {
	ID        string     `json:"id" gorm:"type:varchar(36);primaryKey"`
	UserID    string     `json:"user_id" gorm:"type:varchar(36);not null;index"`
	RoleID    string     `json:"role_id" gorm:"type:varchar(36);not null;index"`
	StartsAt  *time.Time `json:"starts_at,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	GrantedBy string     `json:"granted_by,omitempty" gorm:"type:varchar(36)"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	RevokedBy string     `json:"revoked_by,omitempty" gorm:"type:varchar(36)"`
	Revision  int64      `json:"revision" gorm:"not null;default:1"`
	CreatedAt time.Time  `json:"created_at"`
}

func (UserRole) TableName() string { return "user_roles" }
func (r *UserRole) BeforeCreate(_ *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	if r.Revision == 0 {
		r.Revision = 1
	}
	return nil
}
func (r UserRole) ActiveAt(now time.Time) bool {
	return r.RevokedAt == nil && (r.StartsAt == nil || !now.Before(*r.StartsAt)) && (r.ExpiresAt == nil || now.Before(*r.ExpiresAt))
}

type RoleManagementScope struct {
	ID           string    `json:"id" gorm:"type:varchar(36);primaryKey"`
	RoleID       string    `json:"role_id" gorm:"type:varchar(36);not null;index"`
	ResourceType string    `json:"resource_type" gorm:"type:varchar(32);not null"`
	ResourceID   string    `json:"resource_id" gorm:"type:varchar(64);not null"`
	CreatedBy    string    `json:"created_by,omitempty" gorm:"type:varchar(36)"`
	CreatedAt    time.Time `json:"created_at"`
}

func (RoleManagementScope) TableName() string { return "role_management_scopes" }
func (s *RoleManagementScope) BeforeCreate(_ *gorm.DB) error {
	if s.ID == "" {
		s.ID = uuid.NewString()
	}
	return nil
}

type ServiceAccountStatus string

const (
	ServiceAccountStatusActive   ServiceAccountStatus = "active"
	ServiceAccountStatusDisabled ServiceAccountStatus = "disabled"
)

type ServiceAccount struct {
	ID          string               `json:"id" gorm:"type:varchar(36);primaryKey"`
	Name        string               `json:"name" gorm:"type:varchar(128);not null"`
	Description string               `json:"description" gorm:"type:text;not null;default:''"`
	Status      ServiceAccountStatus `json:"status" gorm:"type:varchar(16);not null;default:active"`
	Revision    int64                `json:"revision" gorm:"not null;default:1"`
	CreatedBy   string               `json:"created_by,omitempty" gorm:"type:varchar(36)"`
	CreatedAt   time.Time            `json:"created_at"`
	UpdatedAt   time.Time            `json:"updated_at"`
	DeletedAt   gorm.DeletedAt       `json:"-" gorm:"index"`
}

func (ServiceAccount) TableName() string { return "service_accounts" }
func (sa *ServiceAccount) BeforeCreate(_ *gorm.DB) error {
	if sa.ID == "" {
		sa.ID = uuid.NewString()
	}
	if sa.Status == "" {
		sa.Status = ServiceAccountStatusActive
	}
	if sa.Revision == 0 {
		sa.Revision = 1
	}
	return nil
}

type ServiceAccountRole struct {
	ID               string     `json:"id" gorm:"type:varchar(36);primaryKey"`
	ServiceAccountID string     `json:"service_account_id" gorm:"type:varchar(36);not null;index"`
	RoleID           string     `json:"role_id" gorm:"type:varchar(36);not null;index"`
	GrantedBy        string     `json:"granted_by,omitempty" gorm:"type:varchar(36)"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
	RevokedBy        string     `json:"revoked_by,omitempty" gorm:"type:varchar(36)"`
	CreatedAt        time.Time  `json:"created_at"`
}

func (ServiceAccountRole) TableName() string { return "service_account_roles" }
func (r *ServiceAccountRole) BeforeCreate(_ *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	return nil
}

type GrantMode string

const (
	GrantModeInherit    GrantMode = "inherit"
	GrantModeRestricted GrantMode = "restricted"
)

type KBRoleGrant struct {
	ID          string      `json:"id" gorm:"type:varchar(36);primaryKey"`
	KBID        string      `json:"kb_id" gorm:"type:varchar(36);not null;uniqueIndex:idx_kb_role_grants_pair"`
	RoleID      string      `json:"role_id" gorm:"type:varchar(36);not null;uniqueIndex:idx_kb_role_grants_pair"`
	Mode        GrantMode   `json:"mode" gorm:"type:varchar(16);not null"`
	Permissions StringArray `json:"permissions,omitempty" gorm:"type:jsonb"`
	StartsAt    *time.Time  `json:"starts_at,omitempty"`
	ExpiresAt   *time.Time  `json:"expires_at,omitempty"`
	GrantedBy   string      `json:"granted_by,omitempty" gorm:"type:varchar(36)"`
	Revision    int64       `json:"revision" gorm:"not null;default:1"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

func (KBRoleGrant) TableName() string { return "kb_role_grants" }

type KBUserGrant struct {
	ID          string      `json:"id" gorm:"type:varchar(36);primaryKey"`
	KBID        string      `json:"kb_id" gorm:"type:varchar(36);not null;uniqueIndex:idx_kb_user_grants_pair"`
	UserID      string      `json:"user_id" gorm:"type:varchar(36);not null;uniqueIndex:idx_kb_user_grants_pair"`
	Permissions StringArray `json:"permissions" gorm:"type:jsonb;not null"`
	Reason      string      `json:"reason" gorm:"type:text;not null;default:''"`
	StartsAt    *time.Time  `json:"starts_at,omitempty"`
	ExpiresAt   *time.Time  `json:"expires_at,omitempty"`
	GrantedBy   string      `json:"granted_by,omitempty" gorm:"type:varchar(36)"`
	Revision    int64       `json:"revision" gorm:"not null;default:1"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

func (KBUserGrant) TableName() string { return "kb_user_grants" }

type KBOwner struct {
	KBID      string    `json:"kb_id" gorm:"type:varchar(36);primaryKey"`
	UserID    string    `json:"user_id" gorm:"type:varchar(36);primaryKey"`
	GrantedBy string    `json:"granted_by,omitempty" gorm:"type:varchar(36)"`
	CreatedAt time.Time `json:"created_at"`
}

func (KBOwner) TableName() string { return "kb_owners" }

type APIKeyRole struct {
	ID                   string    `json:"id" gorm:"type:varchar(36);primaryKey"`
	APIKeyID             uint64    `json:"api_key_id" gorm:"not null;index"`
	UserRoleID           *string   `json:"user_role_id,omitempty" gorm:"type:varchar(36);index"`
	ServiceAccountRoleID *string   `json:"service_account_role_id,omitempty" gorm:"type:varchar(36);index"`
	CreatedAt            time.Time `json:"created_at"`
}

func (APIKeyRole) TableName() string { return "api_key_roles" }
func (r *APIKeyRole) BeforeCreate(_ *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.NewString()
	}
	return nil
}

type MCPEndpointRole struct {
	EndpointID string    `json:"endpoint_id" gorm:"type:varchar(36);primaryKey"`
	UserRoleID string    `json:"user_role_id" gorm:"type:varchar(36);primaryKey"`
	CreatedAt  time.Time `json:"created_at"`
}

func (MCPEndpointRole) TableName() string { return "mcp_endpoint_roles" }

type CredentialAuthorizationStatus string

const (
	CredentialRoleBound         CredentialAuthorizationStatus = "role_bound"
	CredentialPendingAssignment CredentialAuthorizationStatus = "pending_assignment"
	CredentialRevoked           CredentialAuthorizationStatus = "revoked"
)

type CredentialHolderType string

const (
	HolderTypeUser           CredentialHolderType = "user"
	HolderTypeServiceAccount CredentialHolderType = "service_account"
	HolderTypePlatform       CredentialHolderType = "platform"
)

type CredentialActionMode string

const (
	ActionModeInherit    CredentialActionMode = "inherit"
	ActionModeRestricted CredentialActionMode = "restricted"
)
