package access

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
)

// IAMActor describes the effective IAM capabilities, delegation ceiling, and
// management scope of the current authenticated caller.
type IAMActor struct {
	IsSystemAdmin    bool
	PrincipalID      string
	ActorUserID      string
	ActorRole        string
	HolderType       types.CredentialHolderType
	AllowedActions   map[policy.Action]bool
	DelegableActions map[policy.Action]bool
	HasAllScope      bool
	ManagedUserIDs   map[string]bool
	ManagedRoleIDs   map[string]bool
	ManagedKBIDs     map[string]bool
}

// Can reports whether the actor is permitted to perform the given IAM action.
func (a *IAMActor) Can(action policy.Action) bool {
	if a == nil {
		return false
	}
	if a.IsSystemAdmin {
		return !policy.IsForbiddenSystemAction(string(action))
	}
	return a.AllowedActions[action]
}

// CanDelegate reports whether the actor may grant or configure the given action
// on a role or knowledge-base grant.
func (a *IAMActor) CanDelegate(action policy.Action) bool {
	if a == nil {
		return false
	}
	if policy.IsForbiddenSystemAction(string(action)) {
		return false
	}
	def, ok := policy.LookupAction(action)
	if !ok || !def.Assignable {
		return false
	}
	if a.IsSystemAdmin {
		return true
	}
	if !def.Delegable {
		return false
	}
	return a.DelegableActions[action]
}

// CanManageResource reports whether the actor's management scope covers the
// target resource.
func (a *IAMActor) CanManageResource(resourceType, resourceID string) bool {
	if a == nil {
		return false
	}
	if a.IsSystemAdmin || a.HasAllScope {
		return true
	}
	resourceID = strings.TrimSpace(resourceID)
	switch strings.ToLower(strings.TrimSpace(resourceType)) {
	case "user":
		return a.ManagedUserIDs[resourceID]
	case "role":
		return a.ManagedRoleIDs[resourceID]
	case "knowledge_base":
		return a.ManagedKBIDs[resourceID]
	default:
		return false
	}
}

// IsSelfUser reports whether the actor corresponds to the target user ID.
func (a *IAMActor) IsSelfUser(userID string) bool {
	if a == nil || userID == "" {
		return false
	}
	return a.ActorUserID != "" && a.ActorUserID == strings.TrimSpace(userID)
}

// ResolveIAMActor loads the caller's effective IAM actions, delegation ceiling,
// and management scopes from relational tables.
func ResolveIAMActor(ctx context.Context, db *gorm.DB) (*IAMActor, error) {
	if db == nil {
		return nil, errors.New("database handle is required")
	}
	actor := &IAMActor{
		AllowedActions:   make(map[policy.Action]bool),
		DelegableActions: make(map[policy.Action]bool),
		ManagedUserIDs:   make(map[string]bool),
		ManagedRoleIDs:   make(map[string]bool),
		ManagedKBIDs:     make(map[string]bool),
	}

	// 1. API key caller (user-held or service-account-held with manage_iam).
	if scope, ok := types.APIKeyScopeFromContext(ctx); ok {
		if scope.IsPlatform() || !scope.HasCapability(types.APIKeyCapabilityManageIAM) {
			return actor, nil
		}
		actor.HolderType = scope.HolderType
		actor.PrincipalID = scope.HolderID
		actor.ActorRole = "api_key"
		if scope.HolderType == types.HolderTypeUser {
			actor.ActorUserID = scope.HolderID
		} else if scope.HolderType == types.HolderTypeServiceAccount {
			actor.ActorRole = "service_account"
			actor.ActorUserID = "sa:" + scope.HolderID
		}
		roleIDs, err := loadActiveAPIKeyIAMRoleIDs(db.WithContext(ctx), scope, time.Now())
		if err != nil {
			return nil, err
		}
		if len(roleIDs) == 0 {
			return actor, nil
		}
		if err := populateActorFromRoles(db.WithContext(ctx), actor, roleIDs, true, scope.ActionMode, scope.AllowedActions); err != nil {
			return nil, err
		}
		return actor, nil
	}

	// 2. Web user caller.
	caller := types.CallerFromContext(ctx)
	if caller.UserID == "" {
		return nil, ErrUnauthorized
	}
	actor.HolderType = types.HolderTypeUser
	actor.PrincipalID = caller.UserID
	actor.ActorUserID = caller.UserID
	actor.ActorRole = "user"

	// Trusted web system admin has unrestricted IAM authority.
	if types.IsSystemAdminFromContext(ctx) && types.PrincipalAuthSourceFromContext(ctx) == types.AuthSourceWeb {
		actor.IsSystemAdmin = true
		actor.ActorRole = "system_admin"
		actor.HasAllScope = true
		for _, def := range policy.ActionCatalog() {
			actor.AllowedActions[def.Action] = true
			if def.Assignable {
				actor.DelegableActions[def.Action] = true
			}
		}
		return actor, nil
	}

	roleIDs, err := loadActiveUserIAMRoleIDs(db.WithContext(ctx), caller.UserID, time.Now())
	if err != nil {
		return nil, err
	}
	if len(roleIDs) == 0 {
		return actor, nil
	}
	if err := populateActorFromRoles(db.WithContext(ctx), actor, roleIDs, false, types.ActionModeInherit, nil); err != nil {
		return nil, err
	}
	return actor, nil
}

// CheckIAMAction is a convenience helper checking whether the caller has one
// specific IAM action.
func CheckIAMAction(ctx context.Context, db *gorm.DB, action policy.Action) (bool, error) {
	actor, err := ResolveIAMActor(ctx, db)
	if err != nil {
		return false, err
	}
	return actor.Can(action), nil
}

func loadActiveUserIAMRoleIDs(db *gorm.DB, userID string, now time.Time) ([]string, error) {
	type row struct {
		RoleID    string     `gorm:"column:role_id"`
		StartsAt  *time.Time `gorm:"column:starts_at"`
		ExpiresAt *time.Time `gorm:"column:expires_at"`
	}
	var rows []row
	err := db.Raw(`
		SELECT ur.role_id, ur.starts_at, ur.expires_at
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id AND r.status = 'active' AND r.deleted_at IS NULL
		WHERE ur.user_id = ? AND ur.revoked_at IS NULL AND r.kind IN ('iam','hybrid')
	`, userID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	roleIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.StartsAt != nil && now.Before(*r.StartsAt) {
			continue
		}
		if r.ExpiresAt != nil && !now.Before(*r.ExpiresAt) {
			continue
		}
		if !slices.Contains(roleIDs, r.RoleID) {
			roleIDs = append(roleIDs, r.RoleID)
		}
	}
	return roleIDs, nil
}

func loadActiveAPIKeyIAMRoleIDs(db *gorm.DB, scope types.APIKeyScope, now time.Time) ([]string, error) {
	type row struct {
		RoleID    string     `gorm:"column:role_id"`
		StartsAt  *time.Time `gorm:"column:starts_at"`
		ExpiresAt *time.Time `gorm:"column:expires_at"`
	}
	var rows []row
	if scope.HolderType == types.HolderTypeServiceAccount {
		err := db.Raw(`
			SELECT r.id AS role_id, NULL AS starts_at, NULL AS expires_at
			FROM api_key_roles akr
			JOIN service_account_roles sar ON sar.id = akr.service_account_role_id AND sar.revoked_at IS NULL
			JOIN service_accounts sa ON sa.id = sar.service_account_id AND sa.status = 'active' AND sa.deleted_at IS NULL
			JOIN roles r ON r.id = sar.role_id AND r.status = 'active' AND r.deleted_at IS NULL AND r.assignable_to_key = ? AND r.kind IN ('iam','hybrid')
			WHERE akr.api_key_id = ? AND akr.service_account_role_id IS NOT NULL
		`, true, scope.KeyID).Scan(&rows).Error
		if err != nil {
			return nil, err
		}
	} else {
		err := db.Raw(`
			SELECT r.id AS role_id, ur.starts_at, ur.expires_at
			FROM api_key_roles akr
			JOIN user_roles ur ON ur.id = akr.user_role_id AND ur.revoked_at IS NULL
			JOIN users u ON u.id = ur.user_id AND u.is_active = ? AND u.deleted_at IS NULL
			JOIN roles r ON r.id = ur.role_id AND r.status = 'active' AND r.deleted_at IS NULL AND r.assignable_to_key = ? AND r.kind IN ('iam','hybrid')
			WHERE akr.api_key_id = ? AND akr.user_role_id IS NOT NULL
		`, true, true, scope.KeyID).Scan(&rows).Error
		if err != nil {
			return nil, err
		}
	}
	roleIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.StartsAt != nil && now.Before(*r.StartsAt) {
			continue
		}
		if r.ExpiresAt != nil && !now.Before(*r.ExpiresAt) {
			continue
		}
		if !slices.Contains(roleIDs, r.RoleID) {
			roleIDs = append(roleIDs, r.RoleID)
		}
	}
	return roleIDs, nil
}

func populateActorFromRoles(
	db *gorm.DB,
	actor *IAMActor,
	roleIDs []string,
	forAPIKey bool,
	actionMode types.CredentialActionMode,
	allowedActions types.StringArray,
) error {
	var perms []types.RolePermission
	if err := db.Table("role_permissions").Where("role_id IN ?", roleIDs).Find(&perms).Error; err != nil {
		return err
	}
	var restrictSet map[string]struct{}
	if actionMode == types.ActionModeRestricted {
		restrictSet = make(map[string]struct{}, len(allowedActions))
		for _, a := range allowedActions {
			restrictSet[strings.TrimSpace(a)] = struct{}{}
		}
	}
	for _, p := range perms {
		if policy.IsForbiddenSystemAction(p.Action) {
			continue
		}
		act := policy.Action(strings.TrimSpace(p.Action))
		def, ok := policy.LookupAction(act)
		if !ok || !def.Assignable {
			continue
		}
		if forAPIKey && !def.APIKeyAllowed {
			continue
		}
		if p.Allowed {
			if restrictSet == nil || hasAction(restrictSet, string(act)) {
				actor.AllowedActions[act] = true
			}
		}
		if p.Delegable && def.Delegable {
			// Delegation ceiling on restricted credentials cannot exceed credential allowlist if IAM action.
			if restrictSet == nil || !policy.IsIAMAction(act) || hasAction(restrictSet, string(act)) {
				actor.DelegableActions[act] = true
			}
		}
	}

	var scopes []types.RoleManagementScope
	if err := db.Table("role_management_scopes").Where("role_id IN ?", roleIDs).Find(&scopes).Error; err != nil {
		return err
	}
	for _, s := range scopes {
		switch strings.ToLower(strings.TrimSpace(s.ResourceType)) {
		case "all":
			actor.HasAllScope = true
		case "user":
			if id := strings.TrimSpace(s.ResourceID); id != "" {
				actor.ManagedUserIDs[id] = true
			}
		case "role":
			if id := strings.TrimSpace(s.ResourceID); id != "" {
				actor.ManagedRoleIDs[id] = true
			}
		case "knowledge_base":
			if id := strings.TrimSpace(s.ResourceID); id != "" {
				actor.ManagedKBIDs[id] = true
			}
		}
	}
	if !actor.HasAllScope && actor.ActorUserID != "" {
		var createdRoleIDs []string
		if err := db.Table("roles").
			Where("created_by = ? AND deleted_at IS NULL", actor.ActorUserID).
			Pluck("id", &createdRoleIDs).Error; err == nil {
			for _, id := range createdRoleIDs {
				if id != "" {
					actor.ManagedRoleIDs[id] = true
				}
			}
		}
	}
	return nil
}

func hasAction(set map[string]struct{}, action string) bool {
	_, ok := set[action]
	return ok
}
