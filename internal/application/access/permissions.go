package access

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type KBRole struct {
	Name    string          `json:"name"`
	Actions []policy.Action `json:"actions"`
}
type KBMember struct {
	UserID    string        `json:"user_id"`
	Role      policy.Preset `json:"role"`
	Roles     []string      `json:"roles"`
	ExpiresAt *time.Time    `json:"expires_at,omitempty"`
}
type KBIntegration struct {
	Kind  policy.SubjectKind `json:"kind"`
	ID    string             `json:"id"`
	Level policy.Preset      `json:"level"`
}
type Settings struct {
	Revision     int64           `json:"revision"`
	Visibility   string          `json:"visibility"`
	Published    bool            `json:"published"`
	Members      []KBMember      `json:"members"`
	Roles        []KBRole        `json:"roles"`
	Integrations []KBIntegration `json:"integrations"`
}

type PermissionStore struct {
	DB            *gorm.DB
	AllowAllUsers func(context.Context) bool
}

func (store PermissionStore) AllUsersEnabled(ctx context.Context) bool {
	return store.AllowAllUsers != nil && store.AllowAllUsers(ctx)
}

type Candidate struct {
	Status string             `json:"status,omitempty"`
	ID     string             `json:"id"`
	Name   string             `json:"name"`
	Kind   policy.SubjectKind `json:"kind"`
}

var ErrRevision = errors.New("授权配置已变更，请重新加载")

type permissionRow struct {
	KBID     string
	Settings types.JSON
	Revision int64
}

// DocumentTaskScope evaluates the current web user's grants in the same
// snapshot as the progress query. A system role alone grants no document access.
func (store PermissionStore) DocumentTaskScope(ctx context.Context, kbID string) (view, rebuild []string, err error) {
	principal, ok := types.PrincipalFromContext(ctx)
	if _, key := types.APIKeyScopeFromContext(ctx); !ok || key || !types.IsSystemAdminFromContext(ctx) || types.PrincipalAuthSourceFromContext(ctx) != types.AuthSourceWeb || principal.Type != types.PrincipalWebUser || principal.ID == "" {
		return nil, nil, ErrForbidden
	}
	q := store.DB.WithContext(ctx).Table("kb_permissions")
	if kbID != "" {
		q = q.Where("kb_id=?", kbID)
	}
	var rows []permissionRow
	if err := q.Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	for _, row := range rows {
		cfg, err := row.decode()
		if err != nil {
			return nil, nil, err
		}
		read, err := cfg.evaluate(ctx, row.KBID, policy.TaskView)
		if err != nil {
			return nil, nil, err
		}
		if !read.Allowed {
			continue
		}
		view = append(view, row.KBID)
		start, err := cfg.evaluate(ctx, row.KBID, policy.IndexRebuild)
		if err != nil {
			return nil, nil, err
		}
		if start.Allowed {
			rebuild = append(rebuild, row.KBID)
		}
	}
	return view, rebuild, nil
}

// InitialSettings 由创建事务传入已核实的有效所有者。
func InitialSettings(owners []string) Settings {
	s := Settings{Revision: 1, Visibility: "restricted", Members: make([]KBMember, 0, len(owners)), Roles: []KBRole{}, Integrations: []KBIntegration{}}
	for _, id := range owners {
		s.Members = append(s.Members, KBMember{UserID: id, Role: policy.Owner, Roles: []string{}})
	}
	return s
}
func loadSettings(db *gorm.DB, id string) (Settings, error) {
	var row permissionRow
	res := db.Table("kb_permissions").Where("kb_id = ?", id).Limit(1).Find(&row)
	if res.Error != nil {
		return Settings{}, res.Error
	}
	if res.RowsAffected == 0 {
		return Settings{}, errors.New("知识库权限配置缺失")
	}
	return row.decode()
}
func (row permissionRow) decode() (Settings, error) {
	var s Settings
	if row.KBID == "" || json.Unmarshal(row.Settings, &s) != nil || row.Revision < 1 || s.Revision != row.Revision {
		return Settings{}, errors.New("invalid knowledge base policy")
	}
	if err := s.validateStructure(); err != nil {
		return Settings{}, err
	}
	return s, nil
}
func (s Settings) isOwner(uid string) bool {
	for _, m := range s.Members {
		if m.UserID == uid && m.Role == policy.Owner && m.ExpiresAt == nil {
			return true
		}
	}
	return false
}

func candidates(db *gorm.DB, kbID string, ids []string) ([]Candidate, error) {
	var rows []Candidate
	target := "knowledge_base_ids @> jsonb_build_array(CAST(? AS text))"
	if db.Name() == "sqlite" {
		target = "EXISTS (SELECT 1 FROM json_each(knowledge_base_ids) WHERE value = ?)"
	}
	err := db.Raw(`SELECT u.id, u.username AS name, 'user' AS kind FROM users u
 WHERE u.deleted_at IS NULL AND u.is_active AND u.id IN ?
 UNION ALL SELECT CAST(id AS text),name,'api_key' FROM api_keys WHERE scope_type='application' AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at>CURRENT_TIMESTAMP) AND `+target+`
 UNION ALL SELECT id,name,'application' FROM mcp_endpoints WHERE enabled AND deleted_at IS NULL AND `+target+` ORDER BY kind,name,id`, ids, kbID, kbID).Scan(&rows).Error
	return rows, err
}

// Include stale bindings only for the library that already granted them.
// Do not disclose the name of a credential that no longer targets this library.
func integrationChoices(db *gorm.DB, kbID string, choices []Candidate, bindings []KBIntegration) ([]Candidate, error) {
	known := map[string]bool{}
	for i, c := range choices {
		known[string(c.Kind)+":"+c.ID] = true
		choices[i].Status = "active"
	}
	var keys, endpoints []string
	for _, b := range bindings {
		if known[string(b.Kind)+":"+b.ID] {
			continue
		}
		if b.Kind == policy.APIKey {
			keys = append(keys, b.ID)
		} else {
			endpoints = append(endpoints, b.ID)
		}
	}
	if len(keys)+len(endpoints) == 0 {
		return choices, nil
	}
	target := "knowledge_base_ids @> jsonb_build_array(CAST(? AS text))"
	if db.Name() == "sqlite" {
		target = "EXISTS (SELECT 1 FROM json_each(knowledge_base_ids) WHERE value=?)"
	}
	var inactive []Candidate
	err := db.Raw(`SELECT CAST(id AS text) AS id,'api_key' AS kind, name,
 CASE WHEN revoked_at IS NOT NULL THEN 'revoked' ELSE 'expired' END AS status FROM api_keys
 WHERE scope_type='application' AND CAST(id AS text) IN ? AND `+target+` AND (revoked_at IS NOT NULL OR expires_at<=CURRENT_TIMESTAMP)
 UNION ALL SELECT id,'application',name,'disabled' FROM mcp_endpoints WHERE id IN ? AND `+target+` AND NOT enabled AND deleted_at IS NULL`, keys, kbID, endpoints, kbID).Scan(&inactive).Error
	if err != nil {
		return nil, err
	}
	for _, c := range inactive {
		known[string(c.Kind)+":"+c.ID] = true
	}
	for _, b := range bindings {
		if !known[string(b.Kind)+":"+b.ID] {
			inactive = append(inactive, Candidate{ID: b.ID, Kind: b.Kind, Status: "removed"})
		}
	}
	return append(choices, inactive...), nil
}

func (s Settings) validateStructure() error {
	if (s.Visibility != "all_users" && s.Visibility != "restricted") || len(s.Roles) > 64 {
		return errors.New("无效的可见范围或角色数量")
	}
	seen := map[string]bool{}
	roles := map[string]bool{}
	for _, role := range s.Roles {
		if strings.TrimSpace(role.Name) == "" || strings.TrimSpace(role.Name) != role.Name || len([]rune(role.Name)) > 48 || roles[role.Name] || len(role.Actions) == 0 {
			return errors.New("自定义角色名称或动作无效")
		}
		roles[role.Name] = true
		for _, a := range role.Actions {
			if !a.Assignable() {
				return fmt.Errorf("不可委派的动作 %s", a)
			}
		}
	}
	owner := false
	for _, m := range s.Members {
		k := "user:" + m.UserID
		if strings.TrimSpace(m.UserID) == "" || seen[k] {
			return errors.New("成员为空或重复")
		}
		seen[k] = true
		if m.Role != policy.Owner && m.Role != policy.Editor && m.Role != policy.Viewer {
			return errors.New("成员级别无效")
		}
		if m.Role == policy.Owner {
			if m.ExpiresAt != nil {
				return errors.New("所有者不能设置到期时间")
			}
			owner = true
		}
		for _, name := range m.Roles {
			if !roles[name] {
				return errors.New("成员绑定了未知角色")
			}
		}
	}
	if !owner {
		return errors.New("至少保留一位有效的直接所有者")
	}
	for _, m := range s.Integrations {
		k := string(m.Kind) + ":" + m.ID
		if (m.Kind != policy.APIKey && m.Kind != policy.Application) || strings.TrimSpace(m.ID) == "" || seen[k] || (m.Level != policy.Retrieve && m.Level != policy.Read && m.Level != policy.Maintain) {
			return errors.New("应用或凭据重复、失效或权限级别错误")
		}
		seen[k] = true
	}
	return nil
}

func (s Settings) validate(choices []Candidate) error {
	return s.validateChange(choices, nil)
}

// A stale binding may be retained unchanged or removed, never added or upgraded.
func (s Settings) validateChange(choices []Candidate, original []KBIntegration) error {
	if err := s.validateStructure(); err != nil {
		return err
	}
	available := map[string]bool{}
	for _, c := range choices {
		available[string(c.Kind)+":"+c.ID] = c.Status == "" || c.Status == "active"
	}
	for _, m := range s.Members {
		if !available["user:"+m.UserID] {
			return errors.New("账号已停用或不存在")
		}
	}
	for _, m := range s.Integrations {
		if !available[string(m.Kind)+":"+m.ID] && !slices.Contains(original, m) {
			return errors.New("应用或凭据已失效")
		}
	}
	return nil
}

// Configure 对同一知识库的更新串行化。版本检查、所有者校验与审计在同一事务中完成。
func (store PermissionStore) Configure(ctx context.Context, id string, next *Settings) (Settings, []Candidate, error) {
	caller := types.CallerFromContext(ctx)
	var s Settings
	var choices []Candidate
	if _, machine := types.APIKeyScopeFromContext(ctx); machine || caller.UserID == "" {
		return s, nil, ErrForbidden
	}
	err := store.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var kb types.KnowledgeBase
		query := tx.Select("id").Where("id=?", id)
		if next != nil {
			query = query.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := query.First(&kb).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		var err error
		s, err = loadSettings(tx, id)
		if err != nil {
			return err
		}
		if !s.isOwner(caller.UserID) {
			return ErrForbidden
		}
		// 只返回已绑定账号。保存时也核对本次提交的成员，避免暴露完整账号目录。
		ids := []string{caller.UserID}
		members := s.Members
		if next != nil {
			members = next.Members
		}
		for _, member := range members {
			ids = append(ids, member.UserID)
		}
		if next != nil && tx.Name() == "postgres" {
			if err := tx.Exec(`SELECT id FROM users WHERE id IN ? ORDER BY id FOR SHARE`, ids).Error; err != nil {
				return err
			}
		}
		choices, err = candidates(tx, id, ids)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(choices, func(c Candidate) bool { return c.Kind == policy.User && c.ID == caller.UserID }) {
			return ErrForbidden
		}
		if next == nil {
			choices, err = integrationChoices(tx, id, choices, s.Integrations)
			return err
		}
		if next.Revision != s.Revision {
			return ErrRevision
		}
		if next.Visibility == "all_users" && s.Visibility != "all_users" && !store.AllUsersEnabled(ctx) {
			return &InvalidSettings{errors.New("公开注册时须先由系统管理员确认全员可见设置")}
		}
		if err = next.validateChange(choices, s.Integrations); err != nil {
			return &InvalidSettings{err}
		}
		choices, err = integrationChoices(tx, id, choices, next.Integrations)
		if err != nil {
			return err
		}
		updated := *next
		updated.Revision++
		payload, err := json.Marshal(updated)
		if err != nil {
			return err
		}
		result := tx.Exec(`UPDATE kb_permissions SET revision=?,settings=?,updated_at=CURRENT_TIMESTAMP WHERE kb_id=? AND revision=?`, updated.Revision, string(payload), id, s.Revision)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrRevision
		}
		details, _ := json.Marshal(map[string]any{"before": s, "after": updated, "revision": updated.Revision})
		s = updated
		return tx.Create(&types.AuditLog{ActorUserID: caller.UserID, ActorRole: string(policy.Owner), Action: "kb.permissions.update", ScopeType: "knowledge_base", ScopeID: id, TargetType: "knowledge_base", TargetID: id, Outcome: "success", Details: types.JSON(details)}).Error
	})
	return s, choices, err
}

type InvalidSettings struct{ error }

// SearchMembers 仅向当前所有者提供按名称查找有效账号的能力。
func (store PermissionStore) SearchMembers(ctx context.Context, id, query string) ([]Candidate, error) {
	query = strings.TrimSpace(query)
	if query == "" || len([]rune(query)) > 50 {
		return nil, &InvalidSettings{errors.New("请输入用户名")}
	}
	if _, _, err := store.Configure(ctx, id, nil); err != nil {
		return nil, err
	}
	pattern := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(query))
	var rows []Candidate
	err := store.DB.WithContext(ctx).Raw(`SELECT id,username AS name,'user' AS kind FROM users WHERE deleted_at IS NULL AND is_active AND lower(username) LIKE ? ESCAPE '!' ORDER BY username,id LIMIT 20`, "%"+pattern+"%").Scan(&rows).Error
	return rows, err
}
