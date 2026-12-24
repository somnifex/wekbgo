package policy

import (
	"context"
	"slices"
	"strings"
	"time"
)

type SubjectKind string

const (
	User        SubjectKind = "user"
	Application SubjectKind = "application"
	APIKey      SubjectKind = "api_key"
)

// Subject 使用原始认证租户，不能用切换后的执行租户构造。
type Subject struct {
	Kind     SubjectKind
	ID       string
	TenantID uint64
}

type Actor struct {
	Subject
	Active bool
}

type ResourceKind string

const (
	KnowledgeBase ResourceKind = "knowledge_base"
	Platform      ResourceKind = "platform"
)

type State string

const (
	Active    State = "active"
	Suspended State = "suspended"
	Archived  State = "archived"
	Deleted   State = "deleted"
)

// Resource 来自服务端。平台资源的 TenantID 固定为 0，知识库必须有真实归属。
// Published 独立于可用状态。未发布的库仅对已获授权的本租户用户可见。
type Resource struct {
	Kind      ResourceKind
	ID        string
	TenantID  uint64
	State     State
	Published bool
}

type ScopeMode string

const (
	All      ScopeMode = "all"
	Selected ScopeMode = "selected"
	None     ScopeMode = "none"
)

type Scope struct {
	Mode ScopeMode
	IDs  []string
}

func (s Scope) contains(id string) bool {
	switch s.Mode {
	case All:
		return len(s.IDs) == 0
	case Selected:
		return slices.Contains(s.IDs, id)
	default:
		return false
	}
}

type SourceKind string

const (
	DirectMember      SourceKind = "direct_member"
	RoleBinding       SourceKind = "role_binding"
	OrganizationShare SourceKind = "organization_share"
	ApplicationGrant  SourceKind = "application"
	KeyGrant          SourceKind = "api_key"
	PlatformGrant     SourceKind = "platform"
)

// Grant 是一个来源内不可拆分的授权。SourceID 标识具体绑定，不能使用密钥原文。
// 每个自定义角色的不同范围应分别产生一条记录，不能先合并范围再合并动作。
type Grant struct {
	Source              SourceKind
	SourceID            string
	Subject             Subject
	ResourceKind        ResourceKind
	ResourceTenantID    uint64
	Scope               Scope
	Preset              Preset
	Actions             []Action
	Active              bool
	Deny                bool
	StartsAt, ExpiresAt time.Time
}

// GrantSource 每次读取当前有效的绑定及限制。组织共享须先核实双方成员关系，
// 并按共享角色、组织成员角色和调用者租户角色限制动作。读取不完整时返回错误。
type GrantSource interface {
	Grants(ctx context.Context, subject Subject, resource Resource) ([]Grant, error)
}

func (g Grant) matches(s Subject, r Resource) bool {
	if g.Subject != s || g.ResourceKind != r.Kind || g.ResourceTenantID != r.TenantID ||
		!g.Scope.contains(r.ID) || strings.TrimSpace(g.SourceID) == "" {
		return false
	}
	if r.Kind == Platform {
		return g.Source == PlatformGrant && g.Scope.Mode == Selected && s.Kind != Application
	}
	if s.TenantID != r.TenantID {
		return s.Kind == User && g.Source == OrganizationShare && g.Scope.Mode == Selected
	}
	switch s.Kind {
	case User:
		return g.Source == RoleBinding || (g.Source == DirectMember && g.Scope.Mode == Selected)
	case Application:
		return g.Source == ApplicationGrant
	case APIKey:
		return g.Source == KeyGrant
	default:
		return false
	}
}

func (g Grant) covers(action Action) bool {
	if slices.Contains(g.Actions, action) {
		return true
	}
	rule := actions[action]
	if g.Subject.Kind == User {
		return g.Preset.includes(rule.user)
	}
	return g.Preset.includes(rule.machine)
}

func (g Grant) current(now time.Time) bool {
	return g.Active && !now.Before(g.StartsAt) && (g.ExpiresAt.IsZero() || now.Before(g.ExpiresAt))
}
