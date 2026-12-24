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

// PrimePolicies 批量加载列表。缺失或跨租户配置不得进入授权缓存。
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
	tenants := map[string]uint64{}
	for _, kb := range kbs {
		ids = append(ids, kb.ID)
		tenants[kb.ID] = kb.TenantID
	}
	var rows []permissionRow
	if err := p.store.DB.WithContext(ctx).Table("kb_permissions").Where("kb_id IN ?", ids).Find(&rows).Error; err != nil {
		return err
	}
	configs := map[string]Settings{}
	for _, row := range rows {
		s, err := row.decode(tenants[row.KBID])
		if err != nil {
			return err
		}
		configs[row.KBID] = s
	}
	for id, tenant := range tenants {
		s, ok := configs[id]
		if !ok {
			return fmt.Errorf("知识库 %s 的权限配置缺失", id)
		}
		p.settings[strconv.FormatUint(tenant, 10)+":"+id] = s
	}
	return nil
}

// MutationOwner 仅供原创建者门槛使用，租户 Contributor 下限仍由原入口检查。
func MutationOwner(ctx context.Context, kb *types.KnowledgeBase) (string, error) {
	active, allowed, err := EnforcedAction(ctx, kb, "")
	if err != nil {
		return "", err
	}
	if !active {
		return kb.CreatorID, nil
	}
	if allowed && types.CallerFromContext(ctx).TenantID == kb.TenantID {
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
		if p != nil && types.CallerFromContext(ctx).Role.HasPermission(types.TenantRoleContributor) {
			allowed, err := CheckPolicy(ctx, k.KnowledgeBaseID, k.TenantID, policy.ContentEdit, "")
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

func PermissionView(ctx context.Context, kb *types.KnowledgeBase, shared ...types.OrgMemberRole) map[string]any {
	p, _ := ctx.Value(policyKey{}).(*requestPolicy)
	if p == nil {
		return nil
	}
	s, err := p.load(ctx, kb.ID, kb.TenantID)
	if err != nil {
		return nil
	}
	var role types.OrgMemberRole
	if len(shared) > 0 {
		role = shared[0]
	}
	allowed := []policy.Action{}
	for _, a := range []policy.Action{policy.MemberManage, policy.ContentEdit, policy.ContentDelete, policy.AssetDownload, policy.AssetPreview, policy.AssetUpload, policy.AssetMetadata, policy.AssetConvert, policy.TaskView, policy.TaskCancel, policy.SearchCitationView, policy.IndexRebuild, policy.SpaceKeyManage} {
		if d, e := s.evaluate(ctx, kb.ID, kb.TenantID, a, role); e == nil && d.Allowed {
			allowed = append(allowed, a)
		}
	}
	return map[string]any{"allowed_actions": allowed, "visibility": s.Visibility, "published": s.Published}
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
func (p *requestPolicy) load(ctx context.Context, id string, tenant uint64) (Settings, error) {
	if p.store.DB == nil {
		return Settings{}, ErrForbidden
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	key := strconv.FormatUint(tenant, 10) + ":" + id
	if s, ok := p.settings[key]; ok {
		return s, nil
	}
	s, err := loadSettings(p.store.DB.WithContext(ctx), id, tenant)
	if err == nil {
		p.settings[key] = s
	}
	return s, err
}

type grants []policy.Grant

func (g grants) Grants(context.Context, policy.Subject, policy.Resource) ([]policy.Grant, error) {
	return g, nil
}

func (s Settings) evaluate(ctx context.Context, id string, tenant uint64, action policy.Action, shared types.OrgMemberRole) (policy.Decision, error) {
	caller := types.CallerFromContext(ctx)
	actor := policy.Actor{Subject: policy.Subject{Kind: policy.User, ID: caller.UserID, TenantID: caller.TenantID}, Active: true}
	r := policy.Resource{Kind: policy.KnowledgeBase, ID: id, TenantID: tenant, State: policy.Active, Published: s.Published}
	var list grants
	add := func(kind policy.SourceKind, source string, role policy.Preset, actions []policy.Action, expires *time.Time) {
		g := policy.Grant{Source: kind, SourceID: source, Subject: actor.Subject, ResourceKind: r.Kind, ResourceTenantID: tenant, Scope: policy.Scope{Mode: policy.Selected, IDs: []string{id}}, Active: true, Preset: role, Actions: actions}
		if expires != nil {
			g.ExpiresAt = *expires
		}
		list = append(list, g)
	}
	principal, _ := types.PrincipalFromContext(ctx)
	scope, key := types.TenantAPIKeyScopeFromContext(ctx)
	switch {
	case key:
		actor.Kind, actor.ID = policy.APIKey, strconv.FormatUint(scope.KeyID, 10)
		source := policy.KeyGrant
		if ep, ok := ctx.Value(types.MCPEndpointContextKey).(*types.MCPEndpoint); ok && ep != nil && principal.Type == types.PrincipalMCPEndpoint {
			actor.Kind, actor.ID, source = policy.Application, ep.ID, policy.ApplicationGrant
			actor.Active = ep.Enabled && ep.TenantID == caller.TenantID
		} else if scope.KeyID == 0 || scope.IsPlatform() || principal.Type != types.PrincipalAPITenant {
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
	case caller.TenantID != tenant:
		if shared.IsValid() {
			role := policy.Viewer
			if shared.HasPermission(types.OrgRoleEditor) {
				role = policy.Editor
			}
			add(policy.OrganizationShare, id, role, nil, nil)
		}
	default:
		if s.Visibility == "tenant" {
			add(policy.RoleBinding, "tenant", policy.Viewer, nil, nil)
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
	return policy.Evaluate(ctx, list, policy.Request{Actor: actor, Resource: r, Action: action}, time.Time{})
}

// CheckPolicy 叠加于已有租户、Key、组织检查。shared 只能来自已核验的共享关系。
func CheckPolicy(ctx context.Context, id string, tenant uint64, action policy.Action, shared types.OrgMemberRole) (bool, error) {
	p, _ := ctx.Value(policyKey{}).(*requestPolicy)
	if p == nil {
		if authenticatedRequest(ctx) {
			return false, ErrForbidden
		}
		// 内部任务沿用入口已核验的资源范围和操作授权。
		return true, nil
	}
	s, err := p.load(ctx, id, tenant)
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
		action = policy.SpaceView
	}
	d, err := s.evaluate(ctx, id, tenant, action, shared)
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
	allowed, err := CheckPolicy(ctx, kb.ID, kb.TenantID, action, "")
	return true, allowed, err
}

// AllowStoredFile 按租户、实例和路径核对所有父库。匿名签名不能代替知识库成员授权。
func AllowStoredFile(ctx context.Context, tenant uint64, path string, sign bool) bool {
	p, _ := ctx.Value(policyKey{}).(*requestPolicy)
	backendID, physical, scoped := types.ParseStorageBackendPath(path)
	if p == nil || p.store.DB == nil || tenant == 0 || !scoped || types.ParseProviderScheme(physical) == "" {
		return false
	}
	var ids []string
	err := p.store.DB.WithContext(ctx).Raw(`WITH matched AS (
 SELECT id, tenant_id, handle FROM resources
 WHERE tenant_id=? AND storage_backend_id=? AND physical_path IN (?,?)
)
 SELECT k.knowledge_base_id FROM knowledges k WHERE k.tenant_id=? AND k.file_path=?
 UNION SELECT k.knowledge_base_id FROM matched r JOIN resource_bindings b ON b.resource_id=r.id AND b.tenant_id=r.tenant_id
 JOIN knowledges k ON b.owner_type='knowledge' AND b.owner_id=k.id AND k.tenant_id=b.tenant_id
 UNION SELECT k.knowledge_base_id FROM matched r JOIN knowledges k ON k.file_path=('resource://' || r.handle) AND r.tenant_id=k.tenant_id`,
		tenant, backendID, physical, path, tenant, path).Scan(&ids).Error
	if err != nil {
		return false
	}
	for _, id := range ids {
		if sign {
			return false
		}
		if ok, err := CheckPolicy(ctx, id, tenant, policy.AssetDownload, ""); err != nil || !ok {
			return false
		}
	}
	return true
}
