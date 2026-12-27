package interfaces

import (
	"context"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
)

type RolePermissionInput struct {
	Action    string `json:"action"`
	Allowed   bool   `json:"allowed"`
	Delegable bool   `json:"delegable"`
}

type RoleScopeInput struct {
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
}

type CreateRoleRequest struct {
	Code            string                `json:"code"`
	Name            string                `json:"name"`
	Description     string                `json:"description"`
	Kind            types.RoleKind        `json:"kind"`
	AssignableToKey bool                  `json:"assignable_to_key"`
	Permissions     []RolePermissionInput `json:"permissions"`
	Scopes          []RoleScopeInput      `json:"scopes"`
}

type UpdateRoleRequest struct {
	Permissions     []RolePermissionInput `json:"permissions"`
	Scopes          []RoleScopeInput      `json:"scopes"`
	Name            *string               `json:"name"`
	Description     *string               `json:"description"`
	Kind            *types.RoleKind       `json:"kind"`
	AssignableToKey *bool                 `json:"assignable_to_key"`
	Revision        int64                 `json:"revision"`
}

type RoleDetail struct {
	types.Role
	Permissions       []types.RolePermission      `json:"permissions"`
	Scopes            []types.RoleManagementScope `json:"scopes"`
	UserCount         int64                       `json:"user_count"`
	KBGrantCount      int64                       `json:"kb_grant_count"`
	ServiceAccountCnt int64                       `json:"service_account_count"`
}

type RoleImpactPreview struct {
	RoleID                 string `json:"role_id"`
	AffectedUsers          int64  `json:"affected_users"`
	AffectedServiceAccount int64  `json:"affected_service_accounts"`
	AffectedAPIKeys        int64  `json:"affected_api_keys"`
	AffectedMCPEndpoints   int64  `json:"affected_mcp_endpoints"`
	AffectedKnowledgeBases int64  `json:"affected_knowledge_bases"`
}

type GrantUserRoleRequest struct {
	RoleID    string     `json:"role_id"`
	StartsAt  *time.Time `json:"starts_at,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type UserRoleView struct {
	types.UserRole
	RoleCode        string           `json:"role_code"`
	RoleName        string           `json:"role_name"`
	RoleKind        types.RoleKind   `json:"role_kind"`
	RoleStatus      types.RoleStatus `json:"role_status"`
	AssignableToKey bool             `json:"assignable_to_key"`
	Username        string           `json:"username,omitempty"`
	Email           string           `json:"email,omitempty"`
}

type UpsertKBRoleGrantRequest struct {
	RoleID      string          `json:"role_id"`
	Mode        types.GrantMode `json:"mode"`
	Permissions []string        `json:"permissions,omitempty"`
	StartsAt    *time.Time      `json:"starts_at,omitempty"`
	ExpiresAt   *time.Time      `json:"expires_at,omitempty"`
}

type UpsertKBUserGrantRequest struct {
	UserID      string     `json:"user_id"`
	Permissions []string   `json:"permissions"`
	Reason      string     `json:"reason"`
	StartsAt    *time.Time `json:"starts_at,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

type KBOwnerView struct {
	KBID      string    `json:"kb_id"`
	UserID    string    `json:"user_id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	GrantedBy string    `json:"granted_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type KBRoleGrantView struct {
	types.KBRoleGrant
	RoleCode        string           `json:"role_code"`
	RoleName        string           `json:"role_name"`
	RoleStatus      types.RoleStatus `json:"role_status"`
	RolePermissions []string         `json:"role_permissions"`
}

type KBUserGrantView struct {
	types.KBUserGrant
	Username string `json:"username"`
	Email    string `json:"email"`
}

type KBGrantsOverview struct {
	KBID       string            `json:"kb_id"`
	Visibility string            `json:"visibility"`
	Published  bool              `json:"published"`
	Revision   int64             `json:"revision"`
	Owners     []KBOwnerView     `json:"owners"`
	RoleGrants []KBRoleGrantView `json:"role_grants"`
	UserGrants []KBUserGrantView `json:"user_grants"`
}

type CredentialScopePreviewRequest struct {
	CredentialType   string                     `json:"credential_type"` // "api_key" or "mcp"
	UserRoleIDs      []string                   `json:"user_role_ids"`
	KnowledgeBaseIDs []string                   `json:"knowledge_base_ids"`
	ActionMode       types.CredentialActionMode `json:"action_mode"`
	AllowedActions   []string                   `json:"allowed_actions"`
}

type CredentialKBPreview struct {
	KBID             string   `json:"kb_id"`
	KBName           string   `json:"kb_name"`
	RoleActions      []string `json:"role_actions"`
	EffectiveActions []string `json:"effective_actions"`
}

type CredentialScopePreview struct {
	AvailableKnowledgeBases []CredentialKBPreview `json:"available_knowledge_bases"`
	EffectiveKnowledgeBases []CredentialKBPreview `json:"effective_knowledge_bases"`
	AvailableActions        []string              `json:"available_actions"`
	EffectiveActions        []string              `json:"effective_actions"`
	ReadOnlyActions         []string              `json:"read_only_actions"`
}

type IAMSummary struct {
	IsSystemAdmin    bool     `json:"is_system_admin"`
	AllowedActions   []string `json:"allowed_actions"`
	DelegableActions []string `json:"delegable_actions"`
	HasAllScope      bool     `json:"has_all_scope"`
	CanAccessIAM     bool     `json:"can_access_iam"`
}

type IAMService interface {
	MyAccessSummary(context.Context) (*MyAccessSummary, error)
	ListMyKBPermissions(context.Context, MyKBFilter) (*MyKBPage, error)
	PermissionCatalog(ctx context.Context) ([]policy.ActionDefinition, error)
	MyIAMSummary(ctx context.Context) (*IAMSummary, error)
	ListRoles(ctx context.Context, kind string, status string, keyword string) ([]RoleDetail, error)
	GetRole(ctx context.Context, roleID string) (*RoleDetail, error)
	CreateRole(ctx context.Context, req CreateRoleRequest) (*RoleDetail, error)
	UpdateRole(ctx context.Context, roleID string, req UpdateRoleRequest) (*RoleDetail, error)
	SetRoleStatus(ctx context.Context, roleID string, status types.RoleStatus) (*RoleDetail, error)
	DeleteRole(ctx context.Context, roleID string) error
	SetRolePermissions(ctx context.Context, roleID string, perms []RolePermissionInput) (*RoleDetail, error)
	SetRoleScopes(ctx context.Context, roleID string, scopes []RoleScopeInput) (*RoleDetail, error)
	PreviewRoleImpact(ctx context.Context, roleID string) (*RoleImpactPreview, error)

	ListUserRoles(ctx context.Context, userID string, includeRevoked bool) ([]UserRoleView, error)
	GrantUserRole(ctx context.Context, userID string, req GrantUserRoleRequest) (*UserRoleView, error)
	RevokeUserRole(ctx context.Context, userID string, userRoleID string) error
	ListMyRoles(ctx context.Context) ([]UserRoleView, error)
	PreviewMyCredentialScope(ctx context.Context, req CredentialScopePreviewRequest) (*CredentialScopePreview, error)

	ListKBGrants(ctx context.Context, kbID string) (*KBGrantsOverview, error)
	AddKBOwner(ctx context.Context, kbID string, userID string) ([]KBOwnerView, error)
	RemoveKBOwner(ctx context.Context, kbID string, userID string) ([]KBOwnerView, error)
	UpsertKBRoleGrant(ctx context.Context, kbID string, req UpsertKBRoleGrantRequest) (*KBRoleGrantView, error)
	RevokeKBRoleGrant(ctx context.Context, kbID string, roleID string) error
	UpsertKBUserGrant(ctx context.Context, kbID string, req UpsertKBUserGrantRequest) (*KBUserGrantView, error)
	RevokeKBUserGrant(ctx context.Context, kbID string, userID string) error
}

type CreateServiceAccountRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type UpdateServiceAccountRequest struct {
	Name        *string                     `json:"name"`
	Description *string                     `json:"description"`
	Status      *types.ServiceAccountStatus `json:"status"`
}

type ServiceAccountRoleView struct {
	types.ServiceAccountRole
	RoleCode        string           `json:"role_code"`
	RoleName        string           `json:"role_name"`
	RoleKind        types.RoleKind   `json:"role_kind"`
	RoleStatus      types.RoleStatus `json:"role_status"`
	AssignableToKey bool             `json:"assignable_to_key"`
}

type ServiceAccountDetail struct {
	types.ServiceAccount
	Roles    []ServiceAccountRoleView `json:"roles"`
	KeyCount int64                    `json:"key_count"`
}

type IssueServiceAccountKeyRequest struct {
	Name                  string                     `json:"name"`
	ServiceAccountRoleIDs []string                   `json:"service_account_role_ids"`
	KnowledgeBaseIDs      []string                   `json:"knowledge_base_ids"`
	Capabilities          []string                   `json:"capabilities"`
	ActionMode            types.CredentialActionMode `json:"action_mode"`
	AllowedActions        []string                   `json:"allowed_actions"`
	ExpiresAt             *time.Time                 `json:"expires_at,omitempty"`
}

type ServiceAccountService interface {
	List(ctx context.Context) ([]ServiceAccountDetail, error)
	Get(ctx context.Context, id string) (*ServiceAccountDetail, error)
	Create(ctx context.Context, req CreateServiceAccountRequest) (*ServiceAccountDetail, error)
	Update(ctx context.Context, id string, req UpdateServiceAccountRequest) (*ServiceAccountDetail, error)
	Delete(ctx context.Context, id string) error
	GrantRole(ctx context.Context, saID string, roleID string) (*ServiceAccountRoleView, error)
	RevokeRole(ctx context.Context, saID string, saRoleID string) error
	ListKeys(ctx context.Context, saID string) ([]*types.APIKey, error)
	PreviewKeyScope(ctx context.Context, saID string, req IssueServiceAccountKeyRequest) (*CredentialScopePreview, error)
	IssueKey(ctx context.Context, saID string, req IssueServiceAccountKeyRequest) (*APIKeyCreateResult, error)
	RevokeKey(ctx context.Context, saID string, keyID uint64) error
}
