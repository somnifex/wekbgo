package policy

import "testing"

func TestResourceState(t *testing.T) {
	q, g := fixture(User, Owner)
	for _, state := range []State{Suspended, Archived, Deleted, "", "unknown"} {
		q.Resource.State = state
		check(t, q, "resource_unavailable", g)
	}
	q.Resource.State = Active
	q.Resource.Published = false
	check(t, q, "granted", g)
	check(t, q, "no_matching_grant")
	for _, kind := range []SubjectKind{Application, APIKey} {
		machine, grant := fixture(kind, Retrieve)
		machine.Resource = q.Resource
		check(t, machine, "not_published", grant)
		machine.OnBehalfOf = &q.Actor
		check(t, machine, "not_published", grant, g)
		machine.Resource.Published = true
		check(t, machine, "granted", grant, g)
	}
}

func TestKnowledgeBaseBoundaries(t *testing.T) {
	for _, kind := range []SubjectKind{User, APIKey, Application} {
		q, g := fixture(kind, Retrieve)
		if kind == User {
			g.Preset = Owner
		}
		check(t, q, "granted", g)
		q.Resource.ID = "B"
		check(t, q, "no_matching_grant", g)
		g.Scope = Scope{Mode: "all"}
		check(t, q, "no_matching_grant", g)
		g.Scope = Scope{Selected, []string{"B"}}
		g.Subject.ID = "other"
		check(t, q, "no_matching_grant", g)
	}
}

func TestPlatformBoundary(t *testing.T) {
	for _, action := range []Action{PlatformAuditView} {
		q, g := fixture(User, Owner)
		q.Action = action
		g.Actions = []Action{action}
		check(t, q, "invalid_action", g)
		q.Resource = Resource{Kind: Platform, ID: "system", State: Active}
		g.ResourceKind, g.Scope = Platform, Scope{Selected, []string{"system"}}
		check(t, q, "no_matching_grant", g)
		g.Source = PlatformGrant
		check(t, q, "granted", g)
		g.Actions = nil
		check(t, q, "no_matching_grant", g)
		q.Action = SearchExecute
		check(t, q, "invalid_action", g)
		q.Resource = Resource{Kind: KnowledgeBase, ID: "A", State: Active}
		g.Actions = []Action{SearchExecute}
		check(t, q, "no_matching_grant", g)
	}
}

func TestInvalidRequests(t *testing.T) {
	q, g := fixture(User, Owner)
	for _, tc := range []struct {
		change func(*Request)
		reason string
	}{
		{func(r *Request) { r.Actor.Kind = "unknown" }, "invalid_subject"},
		{func(r *Request) { r.Actor.ID = " " }, "invalid_subject"},
		{func(r *Request) { r.OnBehalfOf = &q.Actor }, "invalid_delegation"},
		{func(r *Request) { r.Resource.ID = "" }, "invalid_resource"},
		{func(r *Request) { r.Action = "unsupported" }, "invalid_action"},
	} {
		invalid := q
		tc.change(&invalid)
		g.Actions = []Action{invalid.Action}
		check(t, invalid, tc.reason, g)
	}
	g.SourceID = ""
	check(t, q, "no_matching_grant", g)
}
