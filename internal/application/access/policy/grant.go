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
	ServiceAccount SubjectKind = "service_account"
)

// Subject 只取服务端认证后的主体。
type Subject struct {
	Kind SubjectKind
	ID   string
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

// Resource 由服务端解析，子资源按其真实父库授权。
// Published 独立于可用状态。未发布的库仅对已获授权的登录用户可见。
type Resource struct {
	Kind      ResourceKind
	ID        string
	State     State
	Published bool
}

type ScopeMode string

const (
	Selected ScopeMode = "selected"
	None     ScopeMode = "none"
)

type Scope struct {
	Mode ScopeMode
	IDs  []string
}

func (s Scope) contains(id string) bool {
	return s.Mode == Selected && slices.Contains(s.IDs, id)
}

type SourceKind string

const (
	DirectMember     SourceKind = "direct_member"
	RoleBinding      SourceKind = "role_binding"
	ApplicationGrant SourceKind = "application"
	KeyGrant         SourceKind = "api_key"
	PlatformGrant    SourceKind = "platform"
	KnowledgeOwner   SourceKind = "knowledge_owner"
	SystemAdmin      SourceKind = "system_admin"
)

// Grant 是一个来源内不可拆分的授权。SourceID 标识具体绑定，不能使用密钥原文。
// 每个自定义角色的不同范围应分别产生一条记录，不能先合并范围再合并动作。
type Grant struct {
	Source              SourceKind
	SourceID            string
	Subject             Subject
	ResourceKind        ResourceKind
	Scope               Scope
	Preset              Preset
	Actions             []Action
	Active              bool
	Deny                bool
	StartsAt, ExpiresAt time.Time
}

// GrantSource 每次读取当前有效的绑定及限制，读取不完整时返回错误。
type GrantSource interface {
	Grants(ctx context.Context, subject Subject, resource Resource) ([]Grant, error)
}

func (g Grant) matches(s Subject, r Resource) bool {
	if g.Subject != s || g.ResourceKind != r.Kind ||
		!g.Scope.contains(r.ID) || strings.TrimSpace(g.SourceID) == "" {
		return false
	}
	if r.Kind == Platform {
		return g.Source == PlatformGrant && s.Kind != Application
	}
	switch s.Kind {
	case User:
		return g.Source == RoleBinding || g.Source == DirectMember || g.Source == KnowledgeOwner || g.Source == SystemAdmin
	case Application:
		return g.Source == ApplicationGrant
	case APIKey, ServiceAccount:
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
