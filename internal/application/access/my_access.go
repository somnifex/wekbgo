package access

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
)

// MyAccessReader 固定一次自查使用的网页身份及系统开关。开关读取应在开启只读事务前完成。
type MyAccessReader struct {
	policy          *requestPolicy
	userID          string
	admin, allowAll bool
}

func NewMyAccessReader(ctx context.Context) (*MyAccessReader, error) {
	p, _ := ctx.Value(policyKey{}).(*requestPolicy)
	caller := types.CallerFromContext(ctx)
	principal, ok := types.PrincipalFromContext(ctx)
	_, key := types.APIKeyScopeFromContext(ctx)
	if p == nil || key || !ok || caller.UserID == "" || principal.Type != types.PrincipalWebUser ||
		principal.ID != caller.UserID || principal.ActingVia != "" || types.PrincipalAuthSourceFromContext(ctx) != types.AuthSourceWeb {
		return nil, ErrForbidden
	}
	return &MyAccessReader{
		policy: p, userID: caller.UserID,
		admin: types.IsSystemAdminFromContext(ctx), allowAll: p.store.AllUsersEnabled(ctx),
	}, nil
}

// Visit 只将通过查看权限检查的非临时知识库交给调用方统计和分页。
func (reader *MyAccessReader) Visit(ctx context.Context, tx *gorm.DB, now time.Time, visit func(interfaces.MyKBAccess)) error {
	var libraries []struct {
		KBPolicyMeta
		Name     string
		HasOwner bool
		IsOwner  bool
	}
	err := tx.Table("knowledge_bases k").Select(`k.id AS kb_id,k.name,p.revision,p.visibility,p.published,
 EXISTS(SELECT 1 FROM kb_owners o WHERE o.kb_id=k.id) AS has_owner,
 EXISTS(SELECT 1 FROM kb_owners o WHERE o.kb_id=k.id AND o.user_id=?) AS is_owner`, reader.userID).
		Joins("LEFT JOIN kb_permissions p ON p.kb_id=k.id").Where("k.deleted_at IS NULL AND k.is_temporary = ?", false).
		Order("k.created_at DESC, k.id DESC").Find(&libraries).Error
	if err != nil {
		return err
	}
	rows, err := loadUserGrants(tx, reader.userID, "")
	if err != nil {
		return err
	}
	all := policy.AllKBActions()
	for _, kb := range libraries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !kb.valid() {
			return errors.New("invalid knowledge base policy")
		}
		initial := kbSnapshot{meta: kb.KBPolicyMeta, hasAnyOwner: kb.HasOwner, isOwner: kb.IsOwner}
		snap := rows.assemble(initial, reader.userID, reader.admin, reader.allowAll, now)
		view, err := reader.policy.evaluateAt(ctx, snap, policy.KBView, now)
		if err != nil {
			return err
		}
		if !view.Allowed {
			continue
		}
		item := interfaces.MyKBAccess{KBID: kb.KBID, Name: kb.Name, IsOwner: kb.IsOwner}
		if err := reader.policy.explainKB(ctx, snap, rows.bindings[kb.KBID], now, all, view, &item); err != nil {
			return err
		}
		visit(item)
	}
	return nil
}

// 仅使用允许决策的命中记录，内部来源键不进入响应。一个动作可同时来自多个授权。
func (p *requestPolicy) explainKB(ctx context.Context, snap kbSnapshot, bindings []roleBindingRow, now time.Time, all []policy.Action, view policy.Decision, item *interfaces.MyKBAccess) error {
	roleIDs := make(map[string]string, len(bindings))
	for _, b := range bindings {
		roleIDs[b.sourceID()] = b.RoleID
	}
	sources := make(map[string]*interfaces.MyKBSource, len(snap.grants))
	for _, g := range snap.grants {
		if sources[g.SourceID] != nil {
			return errors.New("duplicate permission source")
		}
		src := &interfaces.MyKBSource{}
		switch g.Source {
		case policy.SystemAdmin:
			src.Type = "system_admin"
		case policy.KnowledgeOwner:
			src.Type = "owner"
		case policy.DirectMember:
			src.Type = "direct"
		case policy.RoleBinding:
			if g.SourceID == "all_users" {
				src.Type = "all_users"
			} else {
				src.Type = "role"
				src.RoleID = roleIDs[g.SourceID]
				if src.RoleID == "" {
					return errors.New("missing role binding")
				}
			}
		default:
			return errors.New("unknown permission source")
		}
		if !g.ExpiresAt.IsZero() {
			src.ExpiresAt = &g.ExpiresAt
		}
		sources[g.SourceID] = src
	}
	allowed := make(map[policy.Action]bool, len(all))
	for _, a := range all {
		d := view
		if a != policy.KBView {
			var err error
			d, err = p.evaluateAt(ctx, snap, a, now)
			if err != nil {
				return err
			}
		}
		if !d.Allowed {
			continue
		}
		allowed[a] = true
		item.AllowedActions = append(item.AllowedActions, a)
		for _, e := range d.Evidence {
			src := sources[e.SourceID]
			if src == nil {
				return errors.New("missing permission source")
			}
			src.Actions = append(src.Actions, a)
		}
	}
	for _, src := range sources {
		if len(src.Actions) > 0 {
			item.Sources = append(item.Sources, *src)
		}
	}
	item.Level, item.Limited = classifyKBAccess(all, allowed)
	return nil
}

// 等级只解释有效动作，不用于鉴权。部分权限按角色编辑器的同名模板逐项比较。
var readerBaseline = []policy.Action{policy.KBView, policy.KBDescribe, policy.AssetView, policy.AssetPreview, policy.ContentView, policy.SearchExecute, policy.SearchCitationView, policy.SearchAnswerUse}
var writerBaseline = append(slices.Clone(readerBaseline), policy.AssetUpload, policy.AssetMetadata, policy.AssetConvert, policy.ContentEdit, policy.ContentTagManage, policy.TaskView)

func coversBaseline(set map[policy.Action]bool, required []policy.Action) bool {
	for _, a := range required {
		if !set[a] {
			return false
		}
	}
	return true
}

func classifyKBAccess(all []policy.Action, set map[policy.Action]bool) (string, bool) {
	full, admin, manage, write, readonly := true, true, false, false, true
	for _, a := range all {
		d, _ := policy.LookupAction(a)
		if !set[a] {
			full = false
			if d.Assignable {
				admin = false
			}
			continue
		}
		if d.ReadOnly {
			continue
		}
		readonly = false
		switch a {
		case policy.KBConfigure, policy.KBDelete, policy.KBPublish, policy.KBKeyManage, policy.KBDataSourceManage, policy.MemberManage:
			manage = true
		case policy.AssetUpload, policy.AssetMetadata, policy.AssetConvert, policy.ContentEdit, policy.ContentDelete, policy.ContentTagManage:
			write = true
		}
	}
	if full {
		return "full", false
	}
	if manage {
		return "manage", !admin
	}
	if write && set[policy.ContentView] {
		return "write", !coversBaseline(set, writerBaseline)
	}
	if readonly {
		return "read", !coversBaseline(set, readerBaseline)
	}
	return "custom", false
}
