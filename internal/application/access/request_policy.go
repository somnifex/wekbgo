package access

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
)

type policyKey struct{}
type actionKey struct{}

// WithPolicyAction 仅改变当前子操作，共享本次请求加载的配置。
func WithPolicyAction(ctx context.Context, action policy.Action) context.Context {
	return context.WithValue(ctx, actionKey{}, action)
}

// authenticatedRequest 区分经过认证中间件的请求与已经准入的内部任务。
func authenticatedRequest(ctx context.Context) bool {
	_, principal := ctx.Value(types.PrincipalContextKey).(types.Principal)
	return principal || types.PrincipalAuthSourceFromContext(ctx) != ""
}

// PrimePolicies 批量加载列表。缺失或无效的配置不得进入授权缓存。
func PrimePolicies(ctx context.Context, kbs []*types.KnowledgeBase) error {
	p, _ := ctx.Value(policyKey{}).(*requestPolicy)
	if len(kbs) == 0 || (p == nil && !authenticatedRequest(ctx)) {
		return nil
	}
	if p == nil || p.store.DB == nil {
		return ErrForbidden
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	ids := make([]string, 0, len(kbs))
	for _, kb := range kbs {
		ids = append(ids, kb.ID)
	}
	var rows []permissionRow
	if err := p.store.DB.WithContext(ctx).Table("kb_permissions").Where("kb_id IN ?", ids).Find(&rows).Error; err != nil {
		return err
	}
	configs := map[string]Settings{}
	for _, row := range rows {
		s, err := row.decode()
		if err != nil {
			return err
		}
		configs[row.KBID] = s
	}
	for _, id := range ids {
		s, ok := configs[id]
		if !ok {
			return fmt.Errorf("知识库 %s 的权限配置缺失", id)
		}
		p.settings[id] = s
	}
	return nil
}

// MutationOwner 将已通过动作校验的调用者映射到写入检查。
func MutationOwner(ctx context.Context, kb *types.KnowledgeBase) (string, error) {
	active, allowed, err := EnforcedAction(ctx, kb, "")
	if err != nil {
		return "", err
	}
	if !active {
		return "", ErrForbidden
	}
	if allowed {
		return types.CallerFromContext(ctx).UserID, nil
	}
	return "", nil
}

// KnowledgeResponse 隐去原件位置和手工稿正文。编辑器需要手工稿正文，预览通过独立接口读取。
func KnowledgeResponse(ctx context.Context, k *types.Knowledge) *types.Knowledge {
	if k == nil {
		return nil
	}
	p, _ := ctx.Value(policyKey{}).(*requestPolicy)
	out := *k
	out.FilePath = ""
	if k.Type == "manual" {
		canEdit := false
		if p != nil {
			allowed, err := CheckPolicy(ctx, k.KnowledgeBaseID, policy.ContentEdit)
			canEdit = err == nil && allowed
		}
		if !canEdit {
			var data map[string]json.RawMessage
			if json.Unmarshal(k.Metadata, &data) == nil {
				delete(data, "content")
				out.Metadata, _ = json.Marshal(data)
			} else {
				out.Metadata = nil
			}
		}
	}
	return &out
}

func KnowledgeResponses(ctx context.Context, rows []*types.Knowledge) []*types.Knowledge {
	if rows == nil {
		return nil
	}
	result := make([]*types.Knowledge, len(rows))
	for i, k := range rows {
		result[i] = KnowledgeResponse(ctx, k)
	}
	return result
}

func PermissionView(ctx context.Context, kb *types.KnowledgeBase) map[string]any {
	p, _ := ctx.Value(policyKey{}).(*requestPolicy)
	if p == nil {
		return nil
	}
	s, err := p.load(ctx, kb.ID)
	if err != nil {
		return nil
	}
	allowed := []policy.Action{}
	for _, a := range []policy.Action{policy.MemberManage, policy.ContentEdit, policy.ContentDelete, policy.AssetDownload, policy.AssetPreview, policy.AssetUpload, policy.AssetMetadata, policy.AssetConvert, policy.TaskView, policy.TaskCancel, policy.SearchExecute, policy.SearchCitationView, policy.IndexRebuild, policy.KBKeyManage} {
		if d, e := s.evaluate(ctx, kb.ID, a); e == nil && d.Allowed {
			allowed = append(allowed, a)
		}
	}
	caller := types.CallerFromContext(ctx)
	direct := false
	if caller.UserID != "" && caller.UserID != kb.CreatorID && caller.KeyID == 0 {
		for _, member := range s.Members {
			if member.UserID == caller.UserID && (member.ExpiresAt == nil || member.ExpiresAt.After(time.Now())) {
				direct = true
				break
			}
		}
	}
	return map[string]any{"directly_granted": direct, "allowed_actions": allowed, "visibility": s.Visibility, "published": s.Published}
}

type requestPolicy struct {
	store    PermissionStore
	action   policy.Action
	mu       sync.Mutex
	settings map[string]Settings
}

// WithPolicy 只在当前请求中复用加载结果。授权主体始终取自原始认证上下文。
func WithPolicy(ctx context.Context, store PermissionStore, action policy.Action) context.Context {
	return context.WithValue(ctx, policyKey{}, &requestPolicy{store: store, action: action, settings: make(map[string]Settings)})
}
func (p *requestPolicy) load(ctx context.Context, id string) (Settings, error) {
	if p.store.DB == nil {
		return Settings{}, ErrForbidden
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if s, ok := p.settings[id]; ok {
		return s, nil
	}
	s, err := loadSettings(p.store.DB.WithContext(ctx), id)
	if err == nil {
		p.settings[id] = s
	}
	return s, err
}

type grants []policy.Grant

func (g grants) Grants(context.Context, policy.Subject, policy.Resource) ([]policy.Grant, error) {
	return g, nil
}

func (s Settings) evaluate(ctx context.Context, id string, action policy.Action) (policy.Decision, error) {
	caller := types.CallerFromContext(ctx)
	actor := policy.Actor{Subject: policy.Subject{Kind: policy.User, ID: caller.UserID}, Active: true}
	r := policy.Resource{Kind: policy.KnowledgeBase, ID: id, State: policy.Active, Published: s.Published}
	var list grants
	add := func(kind policy.SourceKind, source string, role policy.Preset, actions []policy.Action, expires *time.Time) {
		g := policy.Grant{Source: kind, SourceID: source, Subject: actor.Subject, ResourceKind: r.Kind, Scope: policy.Scope{Mode: policy.Selected, IDs: []string{id}}, Active: true, Preset: role, Actions: actions}
		if expires != nil {
			g.ExpiresAt = *expires
		}
		list = append(list, g)
	}
	principal, _ := types.PrincipalFromContext(ctx)
	scope, key := types.APIKeyScopeFromContext(ctx)
	switch {
	case key:
		actor.Kind, actor.ID = policy.APIKey, strconv.FormatUint(scope.KeyID, 10)
		source := policy.KeyGrant
		if ep, ok := ctx.Value(types.MCPEndpointContextKey).(*types.MCPEndpoint); ok && ep != nil && principal.Type == types.PrincipalMCPEndpoint {
			actor.Kind, actor.ID, source = policy.Application, ep.ID, policy.ApplicationGrant
			actor.Active = ep.Enabled && ep.ID != ""
		} else if scope.KeyID == 0 || scope.IsPlatform() || principal.Type != types.PrincipalApplication {
			actor.Active = false
		}
		if !scope.AllowsKnowledgeBase(id) {
			actor.Active = false
		}
		for _, m := range s.Integrations {
			if m.Kind == actor.Kind && m.ID == actor.ID {
				add(source, m.ID, m.Level, nil, nil)
			}
		}
	case principal.Type != types.PrincipalWebUser || principal.ID != caller.UserID:
		actor.Active = false
	default:
		if p, ok := ctx.Value(policyKey{}).(*requestPolicy); s.Visibility == "all_users" && ok && p.store.AllUsersEnabled(ctx) {
			add(policy.RoleBinding, "all_users", policy.Viewer, nil, nil)
		}
		for _, m := range s.Members {
			if m.UserID == caller.UserID {
				add(policy.DirectMember, m.UserID, m.Role, nil, m.ExpiresAt)
				for _, role := range s.Roles {
					if slices.Contains(m.Roles, role.Name) {
						add(policy.RoleBinding, role.Name, "", role.Actions, m.ExpiresAt)
					}
				}
			}
		}
	}
	decision, err := policy.Evaluate(ctx, list, policy.Request{Actor: actor, Resource: r, Action: action}, time.Time{})
	if err != nil || !decision.Allowed || !key || principal.ActingVia == "" {
		return decision, err
	}
	if caller.UserID == "" || principal.ActingVia != "user:"+caller.UserID || types.PrincipalAuthSourceFromContext(ctx) != types.AuthSourceAPISignedToken {
		return policy.Decision{}, ErrForbidden
	}
	// Require a second independent decision for the mapped active account.
	userCtx := context.WithValue(ctx, types.APIKeyScopeContextKey, nil)
	userCtx = types.WithPrincipal(userCtx, types.Principal{Type: types.PrincipalWebUser, ID: caller.UserID})
	return s.evaluate(userCtx, id, action)
}

// CheckPolicy 按本次请求的主体和目标库动作判定。
func CheckPolicy(ctx context.Context, id string, action policy.Action) (bool, error) {
	p, _ := ctx.Value(policyKey{}).(*requestPolicy)
	if p == nil {
		if authenticatedRequest(ctx) {
			return false, ErrForbidden
		}
		return taskAllows(ctx, id, action), nil
	}
	s, err := p.load(ctx, id)
	if err != nil {
		return false, err
	}
	if action == "" {
		action, _ = ctx.Value(actionKey{}).(policy.Action)
		if action == "" {
			action = p.action
		}
	}
	if action == "" {
		action = policy.KBView
	}
	d, err := s.evaluate(ctx, id, action)
	if err != nil {
		return false, err
	}
	if !d.Allowed {
		logger.Infof(ctx, "[kb-policy] kb=%s revision=%d action=%s reason=%s actor=%q", id, s.Revision, action, d.Reason, types.CallerFromContext(ctx).UserID)
	}
	return d.Allowed, nil
}

// EnforcedAction 仅供已解析到真实库的路由及界面使用。
func EnforcedAction(ctx context.Context, kb *types.KnowledgeBase, action policy.Action) (bool, bool, error) {
	p, _ := ctx.Value(policyKey{}).(*requestPolicy)
	if p == nil && !authenticatedRequest(ctx) {
		return false, false, nil
	}
	allowed, err := CheckPolicy(ctx, kb.ID, action)
	return true, allowed, err
}

// AllowStoredFile 检查调用者对文件关联的全部知识库的下载权限。
func AllowStoredFile(ctx context.Context, path string) bool {
	return checkFileParents(ctx, path, false)
}

// HasActiveFileBinding 仅供路由在验证短链或签名后复核实际绑定，不能用于签发授权。
func HasActiveFileBinding(ctx context.Context, path string) bool {
	return checkFileParents(ctx, path, true)
}

func checkFileParents(ctx context.Context, path string, verifiedLink bool) bool {
	p, _ := ctx.Value(policyKey{}).(*requestPolicy)
	backendID, physical, scoped := types.ParseStorageBackendPath(path)
	if p == nil || p.store.DB == nil || !scoped || types.ParseProviderScheme(physical) == "" {
		return false
	}
	var ids []string
	err := p.store.DB.WithContext(ctx).Raw(`WITH matched AS (
 SELECT id, handle FROM resources
 WHERE storage_backend_id=? AND physical_path IN (?,?) AND deleted_at IS NULL AND state='active' AND (expires_at IS NULL OR expires_at>CURRENT_TIMESTAMP)
)
 SELECT k.knowledge_base_id FROM knowledges k WHERE k.deleted_at IS NULL AND k.file_path=?
 UNION SELECT k.knowledge_base_id FROM matched r JOIN resource_bindings b ON b.resource_id=r.id
 JOIN knowledges k ON b.owner_type='knowledge' AND b.owner_id=k.id AND k.deleted_at IS NULL
 UNION SELECT k.knowledge_base_id FROM matched r JOIN knowledges k ON k.deleted_at IS NULL AND k.file_path=('resource://' || r.handle)`,
		backendID, physical, path, path).Scan(&ids).Error
	if err != nil || len(ids) == 0 {
		return false
	}
	// 签名和短链已由路由验证。仍须确认存在有效的父库和文档绑定。
	if verifiedLink {
		var count int64
		return p.store.DB.WithContext(ctx).Model(&types.KnowledgeBase{}).Where("id IN ?", ids).Count(&count).Error == nil && count == int64(len(ids))
	}
	for _, id := range ids {
		if ok, err := CheckPolicy(ctx, id, policy.AssetDownload); err != nil || !ok {
			return false
		}
	}
	return true
}
