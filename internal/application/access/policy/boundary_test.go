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

func TestTenantBoundaries(t *testing.T) {
	q, g := fixture(User, Viewer)
	q.Resource.TenantID = 2
	check(t, q, "no_matching_grant", g)
	g.ResourceTenantID = 2
	check(t, q, "no_matching_grant", g)
	g.Source = RoleBinding
	check(t, q, "no_matching_grant", g)
	g.Source = OrganizationShare
	check(t, q, "granted", g)
	q.Action = ContentEdit
	check(t, q, "no_matching_grant", g)
	q.Action = SearchExecute
	q.Resource.Published = false
	check(t, q, "not_published", g)
	q.Resource.Published = true
	g.Scope = Scope{Mode: All}
	check(t, q, "no_matching_grant", g)
	q.Resource.TenantID = 1
	g.ResourceTenantID = 1
	g.Source = DirectMember
	check(t, q, "no_matching_grant", g)
	g.Source = RoleBinding
	check(t, q, "granted", g)
	q.Actor.TenantID = 2
	check(t, q, "no_matching_grant", g)
}

func TestPlatformBoundary(t *testing.T) {
	for _, action := range []Action{PlatformAuditView, PlatformTenantManage} {
		q, g := fixture(User, Owner)
		q.Action = action
		g.Actions = []Action{action}
		check(t, q, "invalid_action", g)
		q.Resource = Resource{Kind: Platform, ID: "system", State: Active}
		g.ResourceKind, g.ResourceTenantID, g.Scope = Platform, 0, Scope{Selected, []string{"system"}}
		check(t, q, "no_matching_grant", g)
		g.Source = PlatformGrant
		check(t, q, "granted", g)
		g.Actions = nil
		check(t, q, "no_matching_grant", g)
		q.Action = SearchExecute
		check(t, q, "invalid_action", g)
		q.Resource = Resource{Kind: KnowledgeBase, ID: "A", TenantID: 1, State: Active}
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
		{func(r *Request) { r.Actor.TenantID = 0 }, "invalid_subject"},
		{func(r *Request) { r.OnBehalfOf = &q.Actor }, "invalid_delegation"},
		{func(r *Request) { r.Resource.ID = "" }, "invalid_resource"},
		{func(r *Request) { r.Resource.TenantID = 0 }, "invalid_resource"},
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
