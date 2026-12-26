package access

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Settings struct {
	Revision   int64  `json:"revision"`
	Visibility string `json:"visibility"`
	Published  bool   `json:"published"`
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

// DocumentTaskScope evaluates the current web user's grants in the same
// snapshot as the progress query.
func (store PermissionStore) DocumentTaskScope(ctx context.Context, kbID string) (view, rebuild []string, err error) {
	principal, ok := types.PrincipalFromContext(ctx)
	if _, key := types.APIKeyScopeFromContext(ctx); !ok || key || !types.IsSystemAdminFromContext(ctx) || types.PrincipalAuthSourceFromContext(ctx) != types.AuthSourceWeb || principal.Type != types.PrincipalWebUser || principal.ID == "" {
		return nil, nil, ErrForbidden
	}
	q := store.DB.WithContext(ctx).Table("kb_permissions").Select("kb_id, revision, visibility, published")
	if kbID != "" {
		q = q.Where("kb_id=?", kbID)
	}
	var rows []KBPolicyMeta
	if err := q.Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	p := &requestPolicy{
		store:     store,
		metas:     make(map[string]KBPolicyMeta, len(rows)),
		snapshots: make(map[string]kbSnapshot, len(rows)),
	}
	for _, row := range rows {
		if !row.valid() {
			return nil, nil, errors.New("invalid knowledge base policy")
		}
		p.metas[row.KBID] = row
		snap, err := p.snapshot(ctx, row.KBID)
		if err != nil {
			return nil, nil, err
		}
		read, err := p.evaluateWithSnapshot(ctx, snap, policy.TaskView)
		if err != nil {
			return nil, nil, err
		}
		if !read.Allowed {
			continue
		}
		view = append(view, row.KBID)
		start, err := p.evaluateWithSnapshot(ctx, snap, policy.IndexRebuild)
		if err != nil {
			return nil, nil, err
		}
		if start.Allowed {
			rebuild = append(rebuild, row.KBID)
		}
	}
	return view, rebuild, nil
}

// Configure 读取或更新知识库的访问可见性与发布状态，要求所有者、系统管理员或具备 member.manage 权限。
func (store PermissionStore) Configure(ctx context.Context, id string, next *Settings) (Settings, []Candidate, error) {
	caller := types.CallerFromContext(ctx)
	var s Settings
	if _, machine := types.APIKeyScopeFromContext(ctx); machine || caller.UserID == "" {
		return s, nil, ErrForbidden
	}
	requiredAction := policy.MemberView
	if next != nil {
		requiredAction = policy.MemberManage
	}
	if ok, err := CheckPolicy(ctx, id, requiredAction); err != nil {
		return s, nil, err
	} else if !ok {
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
		meta, err := loadKBPolicyMeta(tx, id)
		if err != nil {
			return err
		}
		s = Settings{Revision: meta.Revision, Visibility: meta.Visibility, Published: meta.Published}
		if next == nil {
			return nil
		}
		if next.Revision != s.Revision {
			return ErrRevision
		}
		if next.Visibility != "all_users" && next.Visibility != "restricted" {
			return &InvalidSettings{errors.New("无效的可见范围")}
		}
		if next.Visibility == "all_users" && s.Visibility != "all_users" && !store.AllUsersEnabled(ctx) {
			return &InvalidSettings{errors.New("公开注册时须先由系统管理员确认全员可见设置")}
		}
		updated := *next
		updated.Revision++
		result := tx.Exec(`UPDATE kb_permissions SET revision=?, visibility=?, published=?, updated_at=CURRENT_TIMESTAMP WHERE kb_id=? AND revision=?`, updated.Revision, updated.Visibility, updated.Published, id, s.Revision)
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
	return s, []Candidate{}, err
}

type InvalidSettings struct{ error }

// SearchMembers 仅向具备成员管理权限的主体提供按名称查找有效账号的能力。
func (store PermissionStore) SearchMembers(ctx context.Context, id, query string) ([]Candidate, error) {
	query = strings.TrimSpace(query)
	if query == "" || len([]rune(query)) > 50 {
		return nil, &InvalidSettings{errors.New("请输入用户名")}
	}
	if ok, err := CheckPolicy(ctx, id, policy.MemberManage); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrForbidden
	}
	pattern := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(query))
	var rows []Candidate
	err := store.DB.WithContext(ctx).Raw(`SELECT id,username AS name,'user' AS kind FROM users WHERE deleted_at IS NULL AND is_active AND lower(username) LIKE ? ESCAPE '!' ORDER BY username,id LIMIT 20`, "%"+pattern+"%").Scan(&rows).Error
	return rows, err
}
