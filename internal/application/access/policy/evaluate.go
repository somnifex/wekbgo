package policy

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Request 来自认证适配器，不能从客户端请求体直接反序列化。
// 应用代用户调用时必须提供 OnBehalfOf，使用独立 Key 时还须提供 Credential。
// 独立使用 API Key 时由 Actor 表示该 Key，无需重复传入。
type Request struct {
	Actor      Actor
	OnBehalfOf *Actor
	Credential *Actor
	Resource   Resource
	Action     Action
}

type Evidence struct {
	Subject  Subject
	Source   SourceKind
	SourceID string
	Preset   Preset
}

// Decision 供内部审计使用。对外响应不能直接暴露拒绝原因和授权来源。
type Decision struct {
	Allowed       bool
	Reason        string
	FailedSubject SubjectKind
	Evidence      []Evidence
}

func (q Request) validate() string {
	r := q.Resource
	rule, ok := actions[q.Action]
	if !ok || rule.resource != r.Kind {
		return "invalid_action"
	}
	if strings.TrimSpace(r.ID) == "" || (r.Kind == KnowledgeBase && r.TenantID == 0) || (r.Kind == Platform && r.TenantID != 0) {
		return "invalid_resource"
	}
	switch q.Actor.Kind {
	case User:
		if q.OnBehalfOf != nil || q.Credential != nil {
			return "invalid_delegation"
		}
	case Application, APIKey:
		if u := q.OnBehalfOf; u != nil && (u.Kind != User || u.TenantID != q.Actor.TenantID) {
			return "invalid_delegation"
		}
		if k := q.Credential; k != nil && (q.Actor.Kind != Application || k.Kind != APIKey || k.TenantID != q.Actor.TenantID) {
			return "invalid_credential"
		}
	default:
		return "invalid_subject"
	}
	if r.State != Active {
		return "resource_unavailable"
	}
	internalUser := q.Actor.Kind == User && q.Actor.TenantID == r.TenantID
	if r.Kind == KnowledgeBase && !r.Published && !internalUser {
		return "not_published"
	}
	return ""
}

// Evaluate 的所有主体共享同一个判定时刻。任一参与方没有授权、明确禁止或
// 读取失败都会拒绝整次请求。调用者必须使用服务端时间，零值取当前时间。
func Evaluate(ctx context.Context, source GrantSource, q Request, now time.Time) (Decision, error) {
	if reason := q.validate(); reason != "" {
		return Decision{Reason: reason}, nil
	}
	if source == nil {
		return Decision{Reason: "source_error"}, errors.New("policy: missing grant source")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var evidence []Evidence
	for _, actor := range []*Actor{&q.Actor, q.OnBehalfOf, q.Credential} {
		if actor == nil {
			continue
		}
		denied := Decision{FailedSubject: actor.Kind}
		if actor.TenantID == 0 || strings.TrimSpace(actor.ID) == "" {
			denied.Reason = "invalid_subject"
			return denied, nil
		}
		if !actor.Active {
			denied.Reason = "subject_inactive"
			return denied, nil
		}
		grants, err := source.Grants(ctx, actor.Subject, q.Resource)
		if err != nil {
			denied.Reason = "source_error"
			return denied, err
		}
		matches := decide(actor.Subject, q.Resource, q.Action, now, grants)
		if !matches.Allowed {
			return matches, nil
		}
		evidence = append(evidence, matches.Evidence...)
	}
	return Decision{Allowed: true, Reason: "granted", Evidence: evidence}, nil
}

func decide(s Subject, r Resource, action Action, now time.Time, grants []Grant) Decision {
	result := Decision{Reason: "no_matching_grant", FailedSubject: s.Kind}
	for _, g := range grants {
		if !g.matches(s, r) || !g.covers(action) {
			continue
		}
		if !g.current(now) {
			result.Reason = "grant_inactive"
			continue
		}
		hit := Evidence{Subject: s, Source: g.Source, SourceID: g.SourceID, Preset: g.Preset}
		if g.Deny {
			return Decision{Reason: "explicit_deny", FailedSubject: s.Kind, Evidence: []Evidence{hit}}
		}
		result.Evidence = append(result.Evidence, hit)
	}
	if len(result.Evidence) > 0 {
		return Decision{Allowed: true, Reason: "granted", Evidence: result.Evidence}
	}
	return result
}
