package access

import (
	"context"
	"testing"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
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
	for _, action := range []policy.Action{policy.MemberManage, policy.KBKeyManage, policy.PlatformAuditView, policy.KBPublish, "unknown"} {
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
	ctx := types.WithCaller(context.Background(), types.Caller{UserID: "synthetic"})
	ctx = types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalApplication, ID: "9"})
	ctx = types.WithAPIKeyScope(ctx, types.APIKeyScope{KeyID: 13, KnowledgeBaseIDs: types.StringArray{"kb"}})
	check := func(ctx context.Context, id string, action policy.Action, want bool) {
		t.Helper()
		d, err := s.evaluate(ctx, id, action)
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
	ctx = types.WithPrincipal(ctx, types.MCPEndpointPrincipal("app"))
	ctx = context.WithValue(ctx, types.MCPEndpointContextKey, &types.MCPEndpoint{ID: "app", Enabled: true})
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
	run(`CREATE TABLE kb_permissions(kb_id text,revision int,settings text)`)
	run(`INSERT INTO kb_permissions VALUES ('a',1,'{"revision":1,"visibility":"restricted","members":[{"user_id":"admin","role":"owner"},{"user_id":"u","role":"viewer","roles":["review"]}],"roles":[{"name":"review","actions":["asset.preview"]}]}')`)
	base := types.WithCaller(context.Background(), types.Caller{UserID: "u"})
	base = types.WithPrincipal(base, types.Principal{Type: types.PrincipalWebUser, ID: "u"})
	request := func() context.Context {
		return WithPolicy(base, PermissionStore{DB: db}, policy.SearchExecute)
	}
	ctx := request()
	if err := PrimePolicies(ctx, []*types.KnowledgeBase{{ID: "a"}}); err != nil {
		t.Fatal(err)
	}
	check := func(ctx context.Context, id string, action policy.Action, want bool) {
		t.Helper()
		ok, err := CheckPolicy(ctx, id, action)
		if err != nil || ok != want {
			t.Fatalf("%s %s allowed=%v err=%v", id, action, ok, err)
		}
	}
	if err := PrimePolicies(request(), []*types.KnowledgeBase{{ID: "a"}, {ID: "b"}}); err == nil {
		t.Fatal("批量加载缺少授权记录时必须失败")
	}
	check(ctx, "a", policy.AssetPreview, true)
	k := &types.Knowledge{Type: "manual", KnowledgeBaseID: "a", Metadata: types.JSON(`{"content":"draft text","status":"draft"}`), FilePath: "storage://backend-a/local://files/source"}
	out := KnowledgeResponse(ctx, k)
	if string(out.Metadata) != `{"status":"draft"}` || out.FilePath != "" || k.FilePath == "" {
		t.Fatal("manual metadata must not disclose source text or mutate the stored row")
	}
	run(`CREATE TABLE knowledges(id text,knowledge_base_id text,file_path text)`)
	run(`CREATE TABLE resource_bindings(resource_id text,owner_id text,owner_type text)`)
	run(`CREATE TABLE resources(id text,storage_backend_id text,provider text,physical_path text,handle text)`)
	run(`INSERT INTO knowledges VALUES ('doc','a','storage://backend-a/local://files/source')`)
	run(`INSERT INTO resources VALUES ('file','backend-a','local','local://files/image','img')`)
	run(`INSERT INTO resource_bindings VALUES ('file','doc','knowledge')`)
	run("INSERT INTO resources VALUES ('scoped','backend-a','local','storage://backend-a/local://files/scoped','scoped-handle')")
	run("INSERT INTO knowledges VALUES ('doc2','a','resource://scoped-handle')")
	run("ALTER TABLE resources ADD COLUMN deleted_at datetime")
	run("ALTER TABLE resources ADD COLUMN state text DEFAULT 'active'")
	run("ALTER TABLE resources ADD COLUMN expires_at datetime")
	run("ALTER TABLE knowledges ADD COLUMN deleted_at datetime")
	run("CREATE TABLE knowledge_bases(id text,deleted_at datetime)")
	run("INSERT INTO knowledge_bases VALUES('a',null)")
	if !HasActiveFileBinding(ctx, "storage://backend-a/local://files/image") {
		t.Fatal("未能识别有效的文档附件")
	}
	run("UPDATE resources SET state='deleted' WHERE id='file'")
	if HasActiveFileBinding(ctx, "storage://backend-a/local://files/image") {
		t.Fatal("失效附件不得继续下载")
	}
	for _, path := range []string{"storage://backend-a/local://files/scoped", "storage://backend-a/local://files/source", "local://files/image", "storage://backend-a/local://files/image"} {
		if AllowStoredFile(ctx, path) {
			t.Fatal("raw path returned restricted data", path)
		}
	}
	if HasActiveFileBinding(ctx, "storage://backend-b/local://files/image") {
		t.Fatal("同一路径的其他实例不能被误判为已绑定")
	}
	if AllowStoredFile(ctx, "storage://backend-a/local://files/unrelated") {
		t.Fatal("unbound storage path must not be accessible")
	}
	run(`UPDATE kb_permissions SET revision=2,settings='{"revision":2,"visibility":"restricted","members":[{"role":"owner","user_id":"u"}]}'`)
	if !AllowStoredFile(request(), k.FilePath) || !HasActiveFileBinding(request(), k.FilePath) {
		t.Fatal("owner must use an authenticated request")
	}
	if ok, err := CheckPolicy(ctx, "b", policy.AssetDownload); ok || err == nil {
		t.Fatal("missing policy must fail closed")
	}
	check(WithPolicyAction(ctx, policy.AssetDownload), "a", "", false)
	check(ctx, "a", "", true)
	run(`UPDATE kb_permissions SET revision=3,settings='{"revision":3,"visibility":"restricted","members":[{"role":"owner","user_id":"admin"}]}'`)
	check(request(), "a", policy.AssetPreview, false)
	check(request(), "a", policy.TaskView, false)
	run(`UPDATE kb_permissions SET settings='{"revision":3,"visibility":"all_users"}'`)
	if ok, err := CheckPolicy(request(), "a", policy.KBView); ok || err == nil {
		t.Fatal("缺少所有者时禁止通过全员可见范围放行")
	}
	if ok, err := CheckPolicy(request(), "", policy.AssetView); ok || err == nil {
		t.Fatal("empty knowledge base ID")
	}
	run(`DROP TABLE kb_permissions`)
	if ok, err := CheckPolicy(request(), "a", policy.AssetView); ok || err == nil {
		t.Fatal("missing storage must not fall back")
	}
}
