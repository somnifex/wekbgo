package access

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
)

// KBPolicyMeta holds the relational metadata of a knowledge base policy.
type KBPolicyMeta struct {
	KBID       string `json:"kb_id" gorm:"column:kb_id"`
	Revision   int64  `json:"revision" gorm:"column:revision"`
	Visibility string `json:"visibility" gorm:"column:visibility"`
	Published  bool   `json:"published" gorm:"column:published"`
}

func (m KBPolicyMeta) valid() bool {
	return m.KBID != "" && m.Revision >= 1 && (m.Visibility == "restricted" || m.Visibility == "all_users")
}

type kbSnapshot struct {
	meta        KBPolicyMeta
	hasAnyOwner bool
	isOwner     bool
	directGrant bool
	grants      []policy.Grant
}

func loadKBPolicyMeta(db *gorm.DB, kbID string) (KBPolicyMeta, error) {
	var row KBPolicyMeta
	res := db.Table("kb_permissions").Select("kb_id, revision, visibility, published").Where("kb_id = ?", kbID).Limit(1).Find(&row)
	if res.Error != nil {
		return KBPolicyMeta{}, res.Error
	}
	if res.RowsAffected == 0 {
		return KBPolicyMeta{}, errors.New("知识库权限配置缺失")
	}
	if !row.valid() {
		return KBPolicyMeta{}, errors.New("invalid knowledge base policy")
	}
	return row, nil
}

func loadKBPolicyMetas(db *gorm.DB, ids []string) (map[string]KBPolicyMeta, error) {
	var rows []KBPolicyMeta
	if err := db.Table("kb_permissions").Select("kb_id, revision, visibility, published").Where("kb_id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make(map[string]KBPolicyMeta, len(rows))
	for _, row := range rows {
		if !row.valid() {
			return nil, fmt.Errorf("知识库 %s 的权限配置无效", row.KBID)
		}
		result[row.KBID] = row
	}
	return result, nil
}

func intersectActions(base []policy.Action, allowed []string) []policy.Action {
	if len(base) == 0 || len(allowed) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(allowed))
	for _, a := range allowed {
		set[strings.TrimSpace(a)] = struct{}{}
	}
	out := make([]policy.Action, 0, len(base))
	for _, a := range base {
		if _, ok := set[string(a)]; ok {
			out = append(out, a)
		}
	}
	return out
}

func filterKBActions(raw []string, forAPIKey, forMCP bool) []policy.Action {
	out := make([]policy.Action, 0, len(raw))
	seen := make(map[policy.Action]struct{}, len(raw))
	for _, s := range raw {
		a := policy.Action(strings.TrimSpace(s))
		if _, dup := seen[a]; dup {
			continue
		}
		def, ok := policy.LookupAction(a)
		if !ok || def.Resource != policy.KnowledgeBase || !def.Assignable {
			continue
		}
		if forAPIKey && !def.APIKeyAllowed {
			continue
		}
		if forMCP && !def.MCPAllowed {
			continue
		}
		seen[a] = struct{}{}
		out = append(out, a)
	}
	return out
}

func parseJSONActions(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func mergeWindow(s1, e1, s2, e2 *time.Time) (start, end time.Time, valid bool) {
	if s1 != nil {
		start = *s1
	}
	if s2 != nil && (start.IsZero() || s2.After(start)) {
		start = *s2
	}
	if e1 != nil {
		end = *e1
	}
	if e2 != nil && (end.IsZero() || e2.Before(end)) {
		end = *e2
	}
	if !start.IsZero() && !end.IsZero() && !end.After(start) {
		return time.Time{}, time.Time{}, false
	}
	return start, end, true
}

func loadRoleKBActions(db *gorm.DB, roleIDs []string, forAPIKey, forMCP bool) (map[string][]policy.Action, error) {
	result := make(map[string][]policy.Action, len(roleIDs))
	if len(roleIDs) == 0 {
		return result, nil
	}
	type permRow struct {
		RoleID string `gorm:"column:role_id"`
		Action string `gorm:"column:action"`
	}
	var rows []permRow
	if err := db.Table("role_permissions").Select("role_id, action").Where("role_id IN ? AND allowed = ?", roleIDs, true).Find(&rows).Error; err != nil {
		return nil, err
	}
	grouped := make(map[string][]string, len(roleIDs))
	for _, r := range rows {
		grouped[r.RoleID] = append(grouped[r.RoleID], r.Action)
	}
	for roleID, actions := range grouped {
		result[roleID] = filterKBActions(actions, forAPIKey, forMCP)
	}
	return result, nil
}

func loadKBOwnerIDs(db *gorm.DB, kbID string) ([]string, error) {
	var owners []string
	if err := db.Table("kb_owners").Where("kb_id = ?", kbID).Pluck("user_id", &owners).Error; err != nil {
		return nil, err
	}
	return owners, nil
}

type userGrantRow struct {
	KBID        string     `gorm:"column:kb_id"`
	ID          string     `gorm:"column:id"`
	Permissions []byte     `gorm:"column:permissions"`
	StartsAt    *time.Time `gorm:"column:starts_at"`
	ExpiresAt   *time.Time `gorm:"column:expires_at"`
}
type roleBindingRow struct {
	KBID          string     `gorm:"column:kb_id"`
	UserRoleID    string     `gorm:"column:user_role_id"`
	RoleID        string     `gorm:"column:role_id"`
	URStartsAt    *time.Time `gorm:"column:ur_starts_at"`
	URExpiresAt   *time.Time `gorm:"column:ur_expires_at"`
	GrantID       string     `gorm:"column:grant_id"`
	Mode          string     `gorm:"column:mode"`
	Permissions   []byte     `gorm:"column:permissions"`
	GrantStartsAt *time.Time `gorm:"column:grant_starts_at"`
	GrantExpires  *time.Time `gorm:"column:grant_expires_at"`
}

type userGrants struct {
	direct   map[string][]userGrantRow
	bindings map[string][]roleBindingRow
	actions  map[string][]policy.Action
}

// kbID 为空时批量读取本人的全部绑定，组装时仍逐库、逐角色求交集。
func loadUserGrants(db *gorm.DB, userID, kbID string) (userGrants, error) {
	result := userGrants{direct: make(map[string][]userGrantRow), bindings: make(map[string][]roleBindingRow)}
	direct := db.Table("kb_user_grants").Select("kb_id,id,permissions,starts_at,expires_at").Where("user_id = ?", userID)
	roles := db.Table("user_roles ur").Select(`krg.kb_id, ur.id AS user_role_id, ur.role_id AS role_id,
		       ur.starts_at AS ur_starts_at, ur.expires_at AS ur_expires_at,
		       krg.id AS grant_id, krg.mode AS mode, krg.permissions AS permissions,
		       krg.starts_at AS grant_starts_at, krg.expires_at AS grant_expires_at`).
		Joins("JOIN roles r ON r.id = ur.role_id AND r.status = 'active' AND r.deleted_at IS NULL").
		Joins("JOIN kb_role_grants krg ON krg.role_id = ur.role_id").Where("ur.user_id = ? AND ur.revoked_at IS NULL", userID)
	if kbID != "" {
		direct = direct.Where("kb_id = ?", kbID)
		roles = roles.Where("krg.kb_id = ?", kbID)
	}
	var d []userGrantRow
	if err := direct.Find(&d).Error; err != nil {
		return result, err
	}
	for _, r := range d {
		result.direct[r.KBID] = append(result.direct[r.KBID], r)
	}
	var bindings []roleBindingRow
	if err := roles.Find(&bindings).Error; err != nil {
		return result, err
	}
	ids := map[string]bool{}
	for _, r := range bindings {
		result.bindings[r.KBID] = append(result.bindings[r.KBID], r)
		ids[r.RoleID] = true
	}
	var err error
	result.actions, err = loadRoleKBActions(db, slices.Collect(maps.Keys(ids)), false, false)
	return result, err
}

func resolveUserKBGrants(
	ctx context.Context,
	db *gorm.DB,
	store PermissionStore,
	meta KBPolicyMeta,
	userID string,
	isSystemAdmin bool,
) (kbSnapshot, error) {
	snap := kbSnapshot{meta: meta}
	owners, err := loadKBOwnerIDs(db, meta.KBID)
	if err != nil {
		return snap, err
	}
	rows, err := loadUserGrants(db, userID, meta.KBID)
	if err != nil {
		return snap, err
	}
	snap.hasAnyOwner = len(owners) > 0
	snap.isOwner = slices.Contains(owners, userID)
	allowAll := meta.Visibility == "all_users" && snap.hasAnyOwner && store.AllUsersEnabled(ctx)
	return rows.assemble(snap, userID, isSystemAdmin, allowAll, time.Now()), nil
}

func (r roleBindingRow) sourceID() string {
	return "user_role:" + r.UserRoleID + ":kb_grant:" + r.GrantID
}

func (rows userGrants) assemble(snap kbSnapshot, userID string, isSystemAdmin, allowAll bool, now time.Time) kbSnapshot {
	meta := snap.meta
	subj := policy.Subject{Kind: policy.User, ID: userID}
	scope := policy.Scope{Mode: policy.Selected, IDs: []string{meta.KBID}}

	// 1. System admin (web session only, never inherited by credentials).
	if isSystemAdmin {
		snap.grants = append(snap.grants, policy.Grant{
			Source:       policy.SystemAdmin,
			SourceID:     "system_admin",
			Subject:      subj,
			ResourceKind: policy.KnowledgeBase,
			Scope:        scope,
			Actions:      policy.AllKBActions(),
			Active:       true,
		})
	}

	// 2. Direct KB owner.
	if snap.isOwner {
		snap.grants = append(snap.grants, policy.Grant{
			Source:       policy.KnowledgeOwner,
			SourceID:     "kb_owner:" + meta.KBID,
			Subject:      subj,
			ResourceKind: policy.KnowledgeBase,
			Scope:        scope,
			Actions:      policy.AllKBActions(),
			Active:       true,
		})
	}

	// 3. All-users visibility (only when at least one owner exists and all-users is enabled).
	if meta.Visibility == "all_users" && snap.hasAnyOwner && allowAll {
		snap.grants = append(snap.grants, policy.Grant{
			Source:       policy.RoleBinding,
			SourceID:     "all_users",
			Subject:      subj,
			ResourceKind: policy.KnowledgeBase,
			Scope:        scope,
			Preset:       policy.Viewer,
			Active:       true,
		})
	}

	// 4. Direct per-KB user grant.
	for _, row := range rows.direct[meta.KBID] {
		actions := filterKBActions(parseJSONActions(row.Permissions), false, false)
		if len(actions) == 0 {
			continue
		}
		start, end, valid := mergeWindow(row.StartsAt, row.ExpiresAt, nil, nil)
		if valid && (start.IsZero() || !now.Before(start)) && (end.IsZero() || now.Before(end)) {
			snap.directGrant = true
		}
		snap.grants = append(snap.grants, policy.Grant{
			Source:       policy.DirectMember,
			SourceID:     "kb_user_grant:" + row.ID,
			Subject:      subj,
			ResourceKind: policy.KnowledgeBase,
			Scope:        scope,
			Actions:      actions,
			Active:       valid,
			StartsAt:     start,
			ExpiresAt:    end,
		})
	}

	// 5. Role-based grants (user_roles + active roles + kb_role_grants).
	for _, r := range rows.bindings[meta.KBID] {
		actions := rows.actions[r.RoleID]
		if r.Mode == string(types.GrantModeRestricted) {
			actions = intersectActions(actions, parseJSONActions(r.Permissions))
		} else if r.Mode != string(types.GrantModeInherit) {
			continue
		}
		if len(actions) == 0 {
			continue
		}
		start, end, valid := mergeWindow(r.URStartsAt, r.URExpiresAt, r.GrantStartsAt, r.GrantExpires)
		snap.grants = append(snap.grants, policy.Grant{
			Source:       policy.RoleBinding,
			SourceID:     r.sourceID(),
			Subject:      subj,
			ResourceKind: policy.KnowledgeBase,
			Scope:        scope,
			Actions:      actions,
			Active:       valid,
			StartsAt:     start,
			ExpiresAt:    end,
		})
	}
	return snap
}

func resolveAPIKeyKBGrants(
	db *gorm.DB,
	meta KBPolicyMeta,
	scope types.APIKeyScope,
) (kbSnapshot, error) {
	snap := kbSnapshot{meta: meta}
	subj := policy.Subject{Kind: policy.APIKey, ID: strconv.FormatUint(scope.KeyID, 10)}
	kbScope := policy.Scope{Mode: policy.Selected, IDs: []string{meta.KBID}}

	type keyRoleRow struct {
		BindingID     string     `gorm:"column:binding_id"`
		RoleID        string     `gorm:"column:role_id"`
		URStartsAt    *time.Time `gorm:"column:ur_starts_at"`
		URExpiresAt   *time.Time `gorm:"column:ur_expires_at"`
		GrantID       string     `gorm:"column:grant_id"`
		Mode          string     `gorm:"column:mode"`
		Permissions   []byte     `gorm:"column:permissions"`
		GrantStartsAt *time.Time `gorm:"column:grant_starts_at"`
		GrantExpires  *time.Time `gorm:"column:grant_expires_at"`
	}
	var rows []keyRoleRow
	if err := db.Raw(`
		SELECT akr.id AS binding_id, r.id AS role_id,
		       ur.starts_at AS ur_starts_at, ur.expires_at AS ur_expires_at,
		       krg.id AS grant_id, krg.mode AS mode, krg.permissions AS permissions,
		       krg.starts_at AS grant_starts_at, krg.expires_at AS grant_expires_at
		FROM api_key_roles akr
		JOIN user_roles ur ON ur.id = akr.user_role_id AND ur.revoked_at IS NULL
		JOIN users u ON u.id = ur.user_id AND u.is_active = ? AND u.deleted_at IS NULL
		JOIN roles r ON r.id = ur.role_id AND r.status = 'active' AND r.deleted_at IS NULL AND r.assignable_to_key = ?
		JOIN kb_role_grants krg ON krg.role_id = r.id AND krg.kb_id = ?
		WHERE akr.api_key_id = ? AND akr.user_role_id IS NOT NULL
	`, true, true, meta.KBID, scope.KeyID).Scan(&rows).Error; err != nil {
		return snap, err
	}
	if scope.HolderType == types.HolderTypeServiceAccount {
		var saRows []keyRoleRow
		if err := db.Raw(`
			SELECT akr.id AS binding_id, r.id AS role_id,
			       NULL AS ur_starts_at, NULL AS ur_expires_at,
			       krg.id AS grant_id, krg.mode AS mode, krg.permissions AS permissions,
			       krg.starts_at AS grant_starts_at, krg.expires_at AS grant_expires_at
			FROM api_key_roles akr
			JOIN service_account_roles sar ON sar.id = akr.service_account_role_id AND sar.revoked_at IS NULL
			JOIN service_accounts sa ON sa.id = sar.service_account_id AND sa.status = 'active' AND sa.deleted_at IS NULL
			JOIN roles r ON r.id = sar.role_id AND r.status = 'active' AND r.deleted_at IS NULL AND r.assignable_to_key = ?
			JOIN kb_role_grants krg ON krg.role_id = r.id AND krg.kb_id = ?
			WHERE akr.api_key_id = ? AND akr.service_account_role_id IS NOT NULL
		`, true, meta.KBID, scope.KeyID).Scan(&saRows).Error; err != nil {
			return snap, err
		}
		rows = append(rows, saRows...)
	}
	if len(rows) == 0 {
		return snap, nil
	}
	roleIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if !slices.Contains(roleIDs, r.RoleID) {
			roleIDs = append(roleIDs, r.RoleID)
		}
	}
	rolePerms, err := loadRoleKBActions(db, roleIDs, true, false)
	if err != nil {
		return snap, err
	}
	for _, r := range rows {
		actions := rolePerms[r.RoleID]
		if r.Mode == string(types.GrantModeRestricted) {
			actions = intersectActions(actions, parseJSONActions(r.Permissions))
		} else if r.Mode != string(types.GrantModeInherit) {
			continue
		}
		if scope.ActionMode == types.ActionModeRestricted {
			actions = intersectActions(actions, scope.AllowedActions)
		}
		if len(actions) == 0 {
			continue
		}
		start, end, valid := mergeWindow(r.URStartsAt, r.URExpiresAt, r.GrantStartsAt, r.GrantExpires)
		snap.grants = append(snap.grants, policy.Grant{
			Source:       policy.KeyGrant,
			SourceID:     "api_key_role:" + r.BindingID,
			Subject:      subj,
			ResourceKind: policy.KnowledgeBase,
			Scope:        kbScope,
			Actions:      actions,
			Active:       valid,
			StartsAt:     start,
			ExpiresAt:    end,
		})
	}
	return snap, nil
}

func resolveMCPEndpointKBGrants(
	db *gorm.DB,
	meta KBPolicyMeta,
	ep *types.MCPEndpoint,
) (kbSnapshot, error) {
	snap := kbSnapshot{meta: meta}
	if ep == nil || ep.ID == "" {
		return snap, nil
	}
	subj := policy.Subject{Kind: policy.Application, ID: ep.ID}
	kbScope := policy.Scope{Mode: policy.Selected, IDs: []string{meta.KBID}}

	type mcpRoleRow struct {
		UserRoleID    string     `gorm:"column:user_role_id"`
		RoleID        string     `gorm:"column:role_id"`
		URStartsAt    *time.Time `gorm:"column:ur_starts_at"`
		URExpiresAt   *time.Time `gorm:"column:ur_expires_at"`
		GrantID       string     `gorm:"column:grant_id"`
		Mode          string     `gorm:"column:mode"`
		Permissions   []byte     `gorm:"column:permissions"`
		GrantStartsAt *time.Time `gorm:"column:grant_starts_at"`
		GrantExpires  *time.Time `gorm:"column:grant_expires_at"`
	}
	var rows []mcpRoleRow
	if err := db.Raw(`
		SELECT mer.user_role_id AS user_role_id, r.id AS role_id,
		       ur.starts_at AS ur_starts_at, ur.expires_at AS ur_expires_at,
		       krg.id AS grant_id, krg.mode AS mode, krg.permissions AS permissions,
		       krg.starts_at AS grant_starts_at, krg.expires_at AS grant_expires_at
		FROM mcp_endpoint_roles mer
		JOIN user_roles ur ON ur.id = mer.user_role_id AND ur.revoked_at IS NULL
		JOIN users u ON u.id = ur.user_id AND u.is_active = ? AND u.deleted_at IS NULL
		JOIN roles r ON r.id = ur.role_id AND r.status = 'active' AND r.deleted_at IS NULL AND r.assignable_to_key = ?
		JOIN kb_role_grants krg ON krg.role_id = r.id AND krg.kb_id = ?
		WHERE mer.endpoint_id = ?
	`, true, true, meta.KBID, ep.ID).Scan(&rows).Error; err != nil {
		return snap, err
	}
	if len(rows) == 0 {
		return snap, nil
	}
	roleIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if !slices.Contains(roleIDs, r.RoleID) {
			roleIDs = append(roleIDs, r.RoleID)
		}
	}
	rolePerms, err := loadRoleKBActions(db, roleIDs, false, true)
	if err != nil {
		return snap, err
	}
	for _, r := range rows {
		actions := rolePerms[r.RoleID]
		if r.Mode == string(types.GrantModeRestricted) {
			actions = intersectActions(actions, parseJSONActions(r.Permissions))
		} else if r.Mode != string(types.GrantModeInherit) {
			continue
		}
		if ep.ActionMode == types.ActionModeRestricted {
			actions = intersectActions(actions, ep.AllowedActions)
		}
		if len(actions) == 0 {
			continue
		}
		start, end, valid := mergeWindow(r.URStartsAt, r.URExpiresAt, r.GrantStartsAt, r.GrantExpires)
		snap.grants = append(snap.grants, policy.Grant{
			Source:       policy.ApplicationGrant,
			SourceID:     "mcp_role:" + r.UserRoleID + ":kb_grant:" + r.GrantID,
			Subject:      subj,
			ResourceKind: policy.KnowledgeBase,
			Scope:        kbScope,
			Actions:      actions,
			Active:       valid,
			StartsAt:     start,
			ExpiresAt:    end,
		})
	}
	return snap, nil
}
