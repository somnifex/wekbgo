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

type PermissionStore struct{ DB *gorm.DB }
type Candidate struct {
	ID   string             `json:"id"`
	Name string             `json:"name"`
	Kind policy.SubjectKind `json:"kind"`
}

var ErrRevision = errors.New("授权配置已变更，请重新加载")

type permissionRow struct {
	KBID     string
	Settings types.JSON
	Revision int64
	TenantID uint64
}

// InitialSettings 由创建事务传入已核实的本租户所有者。
func InitialSettings(owners []string) Settings {
	s := Settings{Revision: 1, Visibility: "restricted", Members: make([]KBMember, 0, len(owners)), Roles: []KBRole{}, Integrations: []KBIntegration{}}
	for _, id := range owners {
		s.Members = append(s.Members, KBMember{UserID: id, Role: policy.Owner, Roles: []string{}})
	}
	return s
}
func loadSettings(db *gorm.DB, id string, tenant uint64) (Settings, error) {
	var row permissionRow
	res := db.Table("kb_permissions").Where("kb_id = ?", id).Limit(1).Find(&row)
	if res.Error != nil {
		return Settings{}, res.Error
	}
	if res.RowsAffected == 0 {
		return Settings{}, errors.New("知识库权限配置缺失")
	}
	return row.decode(tenant)
}
func (row permissionRow) decode(tenant uint64) (Settings, error) {
	var s Settings
	if tenant == 0 || row.TenantID != tenant || json.Unmarshal(row.Settings, &s) != nil || row.Revision < 1 || s.Revision != row.Revision {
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

func candidates(db *gorm.DB, tenant uint64) ([]Candidate, error) {
	var rows []Candidate
	err := db.Raw(`SELECT u.id, u.username AS name, 'user' AS kind FROM users u
 JOIN tenant_members tm ON u.id=tm.user_id WHERE tm.tenant_id=? AND tm.status='active' AND tm.deleted_at IS NULL AND u.deleted_at IS NULL AND u.is_active
 UNION ALL SELECT CAST(id AS text),name,'api_key' FROM tenant_api_keys WHERE tenant_id=? AND scope_type='tenant' AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at>CURRENT_TIMESTAMP)
 UNION ALL SELECT id,name,'application' FROM mcp_endpoints WHERE tenant_id=? AND enabled AND deleted_at IS NULL ORDER BY kind,name,id`, tenant, tenant, tenant).Scan(&rows).Error
	return rows, err
}

func (s Settings) validateStructure() error {
	if (s.Visibility != "tenant" && s.Visibility != "restricted") || len(s.Roles) > 64 {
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
	if err := s.validateStructure(); err != nil {
		return err
	}
	available := map[string]bool{}
	for _, c := range choices {
		available[string(c.Kind)+":"+c.ID] = true
	}
	for _, m := range s.Members {
		if !available["user:"+m.UserID] {
			return errors.New("成员已不属于当前租户")
		}
	}
	for _, m := range s.Integrations {
		if !available[string(m.Kind)+":"+m.ID] {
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
	if _, machine := types.TenantAPIKeyScopeFromContext(ctx); machine || caller.UserID == "" || caller.TenantID == 0 {
		return s, nil, ErrForbidden
	}
	err := store.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var kb types.KnowledgeBase
		query := tx.Select("id,tenant_id").Where("id=? AND tenant_id=?", id, caller.TenantID)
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
		s, err = loadSettings(tx, id, caller.TenantID)
		if err != nil {
			return err
		}
		if !s.isOwner(caller.UserID) {
			return ErrForbidden
		}
		// 与成员退出和账户停用串行化，避免并发保存重新写回已撤销的成员。
		if next != nil && tx.Name() == "postgres" {
			ids := []string{caller.UserID}
			for _, member := range next.Members {
				ids = append(ids, member.UserID)
			}
			if err := tx.Exec(`SELECT u.id FROM users u JOIN tenant_members tm ON tm.user_id=u.id
             WHERE tm.tenant_id=? AND u.id IN ? ORDER BY u.id FOR SHARE OF u,tm`, caller.TenantID, ids).Error; err != nil {
				return err
			}
		}
		choices, err = candidates(tx, caller.TenantID)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(choices, func(c Candidate) bool { return c.Kind == policy.User && c.ID == caller.UserID }) {
			return ErrForbidden
		}
		if next == nil {
			return nil
		}
		if next.Revision != s.Revision {
			return ErrRevision
		}
		if err = next.validate(choices); err != nil {
			return &InvalidSettings{err}
		}
		updated := *next
		updated.Revision++
		payload, err := json.Marshal(updated)
		if err != nil {
			return err
		}
		result := tx.Exec(`UPDATE kb_permissions SET revision=?,settings=?,updated_at=CURRENT_TIMESTAMP WHERE kb_id=? AND tenant_id=? AND revision=?`, updated.Revision, string(payload), id, caller.TenantID, s.Revision)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrRevision
		}
		details, _ := json.Marshal(map[string]any{"before": s, "after": updated, "revision": updated.Revision})
		s = updated
		return tx.Create(&types.AuditLog{TenantID: caller.TenantID, ActorUserID: caller.UserID, ActorRole: string(caller.Role), Action: "kb.permissions.update", ScopeType: "knowledge_base", ScopeID: id, TargetType: "knowledge_base", TargetID: id, Outcome: "success", Details: types.JSON(details)}).Error
	})
	return s, choices, err
}

type InvalidSettings struct{ error }
