package access

import (
	"context"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"testing"
	"time"
)

func TestPermissionValidation(t *testing.T) {
	choices := []Candidate{{ID: "u", Kind: policy.User}, {ID: "v", Kind: policy.User}, {ID: "1", Kind: policy.APIKey}}
	s := InitialSettings(nil)
	if s.validate(choices) == nil {
		t.Fatal("missing owner")
	}
	s.Members = []KBMember{{UserID: "u", Role: policy.Owner}, {UserID: "v", Role: policy.Viewer, Roles: []string{"review"}}}
	s.Roles = []KBRole{{Name: "review", Actions: []policy.Action{policy.AssetPreview}}}
	if err := s.validate(choices); err != nil {
		t.Fatal(err)
	}
	for _, action := range []policy.Action{policy.MemberManage, policy.SpaceKeyManage, policy.PlatformTenantManage, policy.SpacePublish, "unknown"} {
		s.Roles[0].Actions[0] = action
		if s.validate(choices) == nil {
			t.Fatal(action)
		}
	}
	s.Roles[0].Actions[0] = policy.AssetDownload
	now := time.Now()
	s.Members[0].ExpiresAt = &now
	if s.validate(choices) == nil {
		t.Fatal("expiring owner")
	}
	s.Members[0].ExpiresAt = nil
	s.Members[1].UserID = "other"
	if s.validate(choices) == nil {
		t.Fatal("non-member")
	}
}

func TestPermissionMachineLevels(t *testing.T) {
	s := Settings{Integrations: []KBIntegration{{Kind: policy.APIKey, ID: "13", Level: policy.Retrieve}, {Kind: policy.Application, ID: "app", Level: policy.Read}}}
	ctx := types.WithCaller(context.Background(), types.Caller{TenantID: 9, UserID: "synthetic"})
	ctx = types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalAPITenant, ID: "9"})
	ctx = types.WithTenantAPIKeyScope(ctx, types.TenantAPIKeyScope{KeyID: 13, KnowledgeBaseIDs: types.StringArray{"kb"}})
	check := func(ctx context.Context, id string, action policy.Action, want bool) {
		t.Helper()
		d, err := s.evaluate(ctx, id, 9, action, "")
		if err != nil || d.Allowed != want {
			t.Fatalf("%s/%s: %+v %v", id, action, d, err)
		}
	}
	check(ctx, "kb", policy.SearchExecute, false)
	s.Published = true
	check(ctx, "kb", policy.SearchExecute, true)
	check(ctx, "other", policy.SearchExecute, false)
	check(ctx, "kb", policy.AssetView, false)
	check(types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalAPIExternalUser, ID: "u"}), "kb", policy.SearchExecute, false)
	ctx = types.WithPrincipal(ctx, types.MCPEndpointPrincipal(9, "app"))
	ctx = context.WithValue(ctx, types.MCPEndpointContextKey, &types.MCPEndpoint{ID: "app", TenantID: 9, Enabled: true})
	check(ctx, "kb", policy.AssetView, true)
	check(ctx, "kb", policy.AssetUpload, false)
	check(ctx, "kb", policy.ContentDelete, false)
}

func TestRequestPolicyRevocationAndScope(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	sqlDB.SetMaxOpenConns(1)
	run := func(sql string) {
		t.Helper()
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	run(`CREATE TABLE kb_permissions(kb_id text,tenant_id int,revision int,settings text)`)
	run(`INSERT INTO kb_permissions VALUES ('a',9,1,'{"revision":1,"visibility":"restricted","members":[{"user_id":"admin","role":"owner"},{"user_id":"u","role":"viewer","roles":["review"]}],"roles":[{"name":"review","actions":["asset.preview"]}]}')`)
	base := types.WithCaller(context.Background(), types.Caller{UserID: "u", TenantID: 9, Role: types.TenantRoleContributor})
	base = types.WithPrincipal(base, types.Principal{Type: types.PrincipalWebUser, ID: "u"})
	request := func() context.Context {
		return WithPolicy(types.WithExecutionTenant(base, 10), PermissionStore{DB: db}, policy.SearchExecute)
	}
	ctx := request()
	if err := PrimePolicies(ctx, []*types.KnowledgeBase{{ID: "a", TenantID: 9}}); err != nil {
		t.Fatal(err)
	}
	check := func(ctx context.Context, id string, action policy.Action, want bool) {
		t.Helper()
		ok, err := CheckPolicy(ctx, id, 9, action, "")
		if err != nil || ok != want {
			t.Fatalf("%s %s allowed=%v err=%v", id, action, ok, err)
		}
	}
	if err := PrimePolicies(request(), []*types.KnowledgeBase{{ID: "a", TenantID: 9}, {ID: "b", TenantID: 9}}); err == nil {
		t.Fatal("批量加载缺少授权记录时必须失败")
	}
	check(ctx, "a", policy.AssetPreview, true)
	k := &types.Knowledge{Type: "manual", TenantID: 9, KnowledgeBaseID: "a", Metadata: types.JSON(`{"content":"draft text","status":"draft"}`), FilePath: "storage://backend-a/local://9/source"}
	out := KnowledgeResponse(ctx, k)
	if string(out.Metadata) != `{"status":"draft"}` || out.FilePath != "" || k.FilePath == "" {
		t.Fatal("manual metadata must not disclose source text or mutate the stored row")
	}
	run(`CREATE TABLE knowledges(id text,tenant_id int,knowledge_base_id text,file_path text)`)
	run(`CREATE TABLE resource_bindings(resource_id text,tenant_id int,owner_id text,owner_type text)`)
	run(`CREATE TABLE resources(id text,tenant_id int,storage_backend_id text,provider text,physical_path text,handle text)`)
	run(`INSERT INTO knowledges VALUES ('doc',9,'a','storage://backend-a/local://9/source')`)
	run(`INSERT INTO resources VALUES ('file',9,'backend-a','local','local://9/image','img')`)
	run(`INSERT INTO resource_bindings VALUES ('file',9,'doc','knowledge')`)
	run("INSERT INTO resources VALUES ('scoped',9,'backend-a','local','storage://backend-a/local://9/scoped','scoped-handle')")
	run("INSERT INTO knowledges VALUES ('doc2',9,'a','resource://scoped-handle')")
	for _, path := range []string{"storage://backend-a/local://9/scoped", "storage://backend-a/local://9/source", "local://9/image", "storage://backend-a/local://9/image"} {
		if AllowStoredFile(ctx, 9, path, false) || AllowStoredFile(ctx, 9, path, true) {
			t.Fatal("raw path or anonymous grant returned restricted data", path)
		}
	}
	if !AllowStoredFile(ctx, 9, "storage://backend-b/local://9/image", true) {
		t.Fatal("同一路径的其他实例不能被误判为已绑定")
	}
	if !AllowStoredFile(ctx, 9, "storage://backend-a/local://9/unrelated", false) {
		t.Fatal("unrelated file proxy changed")
	}
	run(`UPDATE kb_permissions SET revision=2,settings='{"revision":2,"visibility":"restricted","members":[{"role":"owner","user_id":"u"}]}'`)
	if !AllowStoredFile(request(), 9, k.FilePath, false) || AllowStoredFile(request(), 9, k.FilePath, true) {
		t.Fatal("owner must use an authenticated request")
	}
	if ok, err := CheckPolicy(ctx, "b", 9, policy.AssetDownload, ""); ok || err == nil {
		t.Fatal("missing policy must fail closed")
	}
	check(WithPolicyAction(ctx, policy.AssetDownload), "a", "", false)
	check(ctx, "a", "", true)
	run(`UPDATE kb_permissions SET revision=3,settings='{"revision":3,"visibility":"restricted","members":[{"role":"owner","user_id":"admin"}]}'`)
	check(request(), "a", policy.AssetPreview, false)
	check(request(), "a", policy.TaskView, false)
	run(`UPDATE kb_permissions SET settings='{"revision":3,"visibility":"tenant"}'`)
	if ok, err := CheckPolicy(request(), "a", 9, policy.SpaceView, ""); ok || err == nil {
		t.Fatal("缺少所有者时禁止通过租户可见范围放行")
	}
	if ok, err := CheckPolicy(request(), "a", 10, policy.AssetView, ""); ok || err == nil {
		t.Fatal("tenant mismatch")
	}
	run(`DROP TABLE kb_permissions`)
	if ok, err := CheckPolicy(request(), "a", 9, policy.AssetView, ""); ok || err == nil {
		t.Fatal("missing storage must not fall back")
	}
}
