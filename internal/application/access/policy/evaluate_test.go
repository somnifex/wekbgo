package policy

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// 刻意返回混合主体和资源的记录，验证判定器自行检查绑定关系。
type bindings []Grant

func (b bindings) Grants(context.Context, Subject, Resource) ([]Grant, error) { return b, nil }

var instant = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func fixture(kind SubjectKind, preset Preset) (Request, Grant) {
	subject := Subject{Kind: kind, ID: "one", TenantID: 1}
	q := Request{Actor: Actor{subject, true}, Action: SearchExecute,
		Resource: Resource{Kind: KnowledgeBase, ID: "A", TenantID: 1, State: Active, Published: true}}
	source := map[SubjectKind]SourceKind{User: DirectMember, Application: ApplicationGrant, APIKey: KeyGrant}[kind]
	g := Grant{Source: source, SourceID: string(source), Subject: subject, ResourceKind: KnowledgeBase, ResourceTenantID: 1,
		Scope: Scope{Selected, []string{"A"}}, Preset: preset, Active: true}
	return q, g
}

func check(t *testing.T, q Request, want string, grants ...Grant) Decision {
	t.Helper()
	d, err := Evaluate(t.Context(), bindings(grants), q, instant)
	if err != nil || d.Allowed != (want == "granted") || d.Reason != want {
		t.Fatalf("%s %s %s: want %s, got %+v, err %v", q.Actor.Kind, q.Resource.ID, q.Action, want, d, err)
	}
	return d
}

func TestPresetMatrix(t *testing.T) {
	viewer := []Action{SpaceView, AssetView, SearchExecute, SearchAnswerUse}
	editor := slices.Concat(viewer, []Action{ContentEdit, AssetUpload, AssetMetadata, AssetConvert, TaskView})
	owner := slices.Concat(editor, []Action{SpaceDescribe, SpaceRename, SpacePublish, SpaceKeyManage, MemberView, MemberManage,
		AssetPreview, AssetDownload, AssetEnable, SearchCitationView, ContentDelete, IndexRebuild, TaskCancel})
	retrieve := []Action{SpaceView, SearchExecute}
	read := slices.Concat(retrieve, []Action{AssetView, SearchCitationView, AssetPreview, AssetDownload})
	maintain := slices.Concat(read, []Action{AssetUpload, AssetEnable, AssetMetadata, AssetConvert})
	if len(actions) != len(owner)+2 {
		t.Fatal("请同步更新动作矩阵及平台动作测试")
	}
	for _, tc := range []struct {
		kind   SubjectKind
		preset Preset
		want   []Action
	}{
		{User, Viewer, viewer}, {User, Editor, editor}, {User, Owner, owner},
		{Application, Retrieve, retrieve}, {Application, Read, read}, {Application, Maintain, maintain},
		{APIKey, Retrieve, retrieve}, {APIKey, Read, read}, {APIKey, Maintain, maintain},
		{Application, Owner, nil}, {User, Maintain, nil}, {APIKey, Owner, nil}, {User, "unknown", nil},
	} {
		t.Run(string(tc.kind)+"/"+string(tc.preset), func(t *testing.T) {
			q, g := fixture(tc.kind, tc.preset)
			for _, a := range owner {
				q.Action = a
				want := "no_matching_grant"
				if slices.Contains(tc.want, a) {
					want = "granted"
				}
				check(t, q, want, g)
			}
		})
	}
}

func TestRoleBindingsAndRevocation(t *testing.T) {
	q, member := fixture(User, Viewer)
	a, b := member, member
	a.Source, a.SourceID, a.Preset, a.Actions = RoleBinding, "publish-A", "", []Action{SpacePublish, SearchExecute}
	b.Source, b.SourceID, b.Preset, b.Scope = RoleBinding, "edit-B", Editor, Scope{Selected, []string{"B"}}
	grants := bindings{member, a, b}
	d := check(t, q, "granted", grants...)
	if len(d.Evidence) != 2 || d.Evidence[1].SourceID != "publish-A" {
		t.Fatalf("授权来源不完整 %+v", d)
	}
	q.Action = ContentEdit
	check(t, q, "no_matching_grant", grants...)
	q.Action = SpacePublish
	check(t, q, "granted", grants...)
	q.Resource.ID = "B"
	check(t, q, "no_matching_grant", grants...)
	grants[1].Active = false
	q.Resource.ID = "A"
	check(t, q, "grant_inactive", grants...)
	q.Action = SearchExecute
	d = check(t, q, "granted", grants...)
	if len(d.Evidence) != 1 || d.Evidence[0].Source != DirectMember {
		t.Fatalf("撤权后的来源错误 %+v", d)
	}
	grants[0].Active = false
	check(t, q, "grant_inactive", grants...)
	q.Resource.ID, q.Action = "B", ContentEdit
	check(t, q, "granted", grants...)
}

func TestExplicitDenyAndValidity(t *testing.T) {
	q, g := fixture(User, Viewer)
	g.StartsAt = instant
	g.ExpiresAt = instant.Add(time.Second)
	check(t, q, "granted", g)
	block := g
	block.Deny, block.SourceID, block.Preset, block.Actions = true, "block", "", []Action{SearchExecute}
	for _, grants := range []bindings{{g, block}, {block, g}} {
		d := check(t, q, "explicit_deny", grants...)
		if len(d.Evidence) != 1 || d.Evidence[0].SourceID != "block" {
			t.Fatalf("拒绝来源错误 %+v", d)
		}
	}
	q.Action = SpaceView
	check(t, q, "granted", g, block)
	q.Action = SearchExecute
	block.ExpiresAt = instant
	check(t, q, "granted", g, block)
	g.ExpiresAt = instant
	check(t, q, "grant_inactive", g)
	g.StartsAt, g.ExpiresAt = instant.Add(time.Nanosecond), time.Time{}
	check(t, q, "grant_inactive", g)
	q.Actor.Active = false
	check(t, q, "subject_inactive")
}

func TestKeyScope(t *testing.T) {
	q, g := fixture(APIKey, Retrieve)
	ids := []string{"A"}
	for _, s := range []Scope{{}, {Mode: None}, {Mode: Selected}, {Mode: All, IDs: ids}, {Mode: "other", IDs: ids}, {Mode: Selected, IDs: []string{"B"}}} {
		g.Scope = s
		check(t, q, "no_matching_grant", g)
	}
	for _, s := range []Scope{{Mode: All}, {Mode: Selected, IDs: ids}} {
		g.Scope = s
		q.Action = SearchExecute
		check(t, q, "granted", g)
		q.Action = AssetDownload
		check(t, q, "no_matching_grant", g)
	}
	q.Action = SearchExecute
	q.Resource.TenantID, g.ResourceTenantID, g.Scope = 2, 2, Scope{Mode: All}
	check(t, q, "no_matching_grant", g)
}

func TestDelegatedIntersection(t *testing.T) {
	q, app := fixture(Application, Read)
	uq, user := fixture(User, Viewer)
	kq, key := fixture(APIKey, Retrieve)
	q.OnBehalfOf, q.Credential = &uq.Actor, &kq.Actor
	grants := bindings{app, user, key}
	d := check(t, q, "granted", grants...)
	if len(d.Evidence) != 3 {
		t.Fatalf("缺少授权来源 %+v", d)
	}
	for i, g := range grants {
		subset := slices.Delete(slices.Clone(grants), i, i+1)
		d = check(t, q, "no_matching_grant", subset...)
		if d.FailedSubject != g.Subject.Kind || len(d.Evidence) != 0 {
			t.Fatalf("不应返回部分成功 %+v", d)
		}
	}
	q.Action = AssetDownload
	check(t, q, "no_matching_grant", app, user, key)
	user.Actions = []Action{AssetDownload}
	check(t, q, "no_matching_grant", app, user, key)
	key.Preset = Read
	check(t, q, "granted", app, user, key)
	q.Credential.Active = false
	check(t, q, "subject_inactive", app, user, key)
	q.Credential = &uq.Actor
	check(t, q, "invalid_credential", app, user, key)
	q.Credential = nil
	q.OnBehalfOf.TenantID = 2
	check(t, q, "invalid_delegation", app, user)
}

type failedSource struct {
	grant Grant
	err   error
}

func (s failedSource) Grants(context.Context, Subject, Resource) ([]Grant, error) {
	return []Grant{s.grant}, s.err
}

func TestSourceFailure(t *testing.T) {
	q, g := fixture(User, Owner)
	failure := errors.New("lookup failed")
	d, err := Evaluate(t.Context(), failedSource{g, failure}, q, time.Time{})
	if !errors.Is(err, failure) || d.Allowed || d.Reason != "source_error" {
		t.Fatalf("%+v %v", d, err)
	}
	d, err = Evaluate(t.Context(), nil, q, instant)
	if err == nil || d.Allowed {
		t.Fatalf("%+v %v", d, err)
	}
}
