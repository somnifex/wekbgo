package access

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestRelationalRoleAndCredentialActionRestriction(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	initAccessTestSchema(t, db)
	for _, sql := range []string{
		`INSERT INTO users(id,username,is_active,is_system_admin) VALUES ('u','User',1,0),('admin','Admin',1,1)`,
		`INSERT INTO kb_permissions(kb_id,revision,visibility,published) VALUES ('kb',1,'restricted',true)`,
		`INSERT INTO kb_owners(kb_id,user_id) VALUES ('kb','admin')`,
		`INSERT INTO roles(id,code,name,kind,status,assignable_to_key) VALUES ('r1','editor','Editor','business','active',1)`,
		`INSERT INTO role_permissions(role_id,action,allowed,delegable) VALUES ('r1','kb.view',1,0),('r1','search.execute',1,0),('r1','asset.view',1,0),('r1','content.edit',1,0)`,
		`INSERT INTO user_roles(id,user_id,role_id) VALUES ('ur1','u','r1')`,
		`INSERT INTO kb_role_grants(id,kb_id,role_id,mode,permissions) VALUES ('g1','kb','r1','restricted','["kb.view","search.execute","content.edit"]')`,
		`INSERT INTO api_key_roles(id,api_key_id,user_role_id) VALUES ('akr1',13,'ur1')`,
		`INSERT INTO mcp_endpoint_roles(endpoint_id,user_role_id) VALUES ('app','ur1')`,
	} {
		require.NoError(t, db.Exec(sql).Error)
	}

	// Restricted role grant must not allow asset.view even though role has it.
	uCtx := types.WithCaller(context.Background(), types.Caller{UserID: "u"})
	uCtx = types.WithPrincipal(uCtx, types.Principal{Type: types.PrincipalWebUser, ID: "u"})
	uCtx = WithPolicy(uCtx, PermissionStore{DB: db}, policy.KBView)
	ok, err := CheckPolicy(uCtx, "kb", policy.SearchExecute)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = CheckPolicy(uCtx, "kb", policy.ContentEdit)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = CheckPolicy(uCtx, "kb", policy.AssetView)
	require.NoError(t, err)
	require.False(t, ok)

	// Personal API key with restricted action_mode narrows to read-only subset.
	kCtx := types.WithCaller(context.Background(), types.Caller{KeyID: 13})
	kCtx = types.WithPrincipal(kCtx, types.Principal{Type: types.PrincipalApplication, ID: "13"})
	kCtx = types.WithAPIKeyScope(kCtx, types.APIKeyScope{
		KeyID:            13,
		ScopeType:        types.APIKeyScopeApplication,
		HolderType:       types.HolderTypeUser,
		HolderID:         "u",
		ActionMode:       types.ActionModeRestricted,
		AllowedActions:   types.StringArray{"search.execute"},
		KnowledgeBaseIDs: types.StringArray{"kb"},
	})
	kCtx = WithPolicy(kCtx, PermissionStore{DB: db}, policy.SearchExecute)
	ok, err = CheckPolicy(kCtx, "kb", policy.SearchExecute)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = CheckPolicy(kCtx, "kb", policy.ContentEdit)
	require.NoError(t, err)
	require.False(t, ok)

	// MCP endpoint bound to ur1 with inherit mode gets intersection of role + kb_grant + MCPAllowed.
	mCtx := types.WithCaller(context.Background(), types.Caller{KeyID: 0})
	mCtx = types.WithPrincipal(mCtx, types.MCPEndpointPrincipal("app"))
	mCtx = types.WithAPIKeyScope(mCtx, types.APIKeyScope{KeyID: 0, KnowledgeBaseIDs: types.StringArray{"kb"}})
	mCtx = context.WithValue(mCtx, types.MCPEndpointContextKey, &types.MCPEndpoint{
		ID:               "app",
		Enabled:          true,
		ActionMode:       types.ActionModeRestricted,
		AllowedActions:   types.StringArray{"search.execute"},
		KnowledgeBaseIDs: types.StringArray{"kb"},
	})
	mCtx = WithPolicy(mCtx, PermissionStore{DB: db}, policy.SearchExecute)
	ok, err = CheckPolicy(mCtx, "kb", policy.SearchExecute)
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = CheckPolicy(mCtx, "kb", policy.ContentEdit)
	require.NoError(t, err)
	require.False(t, ok)

	// Revoking user_role immediately revokes key & MCP; re-granting with new id does not revive old key.
	require.NoError(t, db.Exec(`UPDATE user_roles SET revoked_at=CURRENT_TIMESTAMP WHERE id='ur1'`).Error)
	require.NoError(t, db.Exec(`INSERT INTO user_roles(id,user_id,role_id) VALUES ('ur2','u','r1')`).Error)
	kCtx2 := WithPolicy(kCtx, PermissionStore{DB: db}, policy.SearchExecute)
	ok, err = CheckPolicy(kCtx2, "kb", policy.SearchExecute)
	require.NoError(t, err)
	require.False(t, ok)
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
	initAccessTestSchema(t, db)
	run(`INSERT INTO kb_permissions(kb_id,revision,visibility,published) VALUES ('a',1,'restricted',false)`)
	run(`INSERT INTO kb_owners(kb_id,user_id) VALUES ('a','admin')`)
	run(`INSERT INTO kb_user_grants(id,kb_id,user_id,permissions) VALUES ('ug1','a','u','["kb.view","search.execute","asset.preview"]')`)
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
	run(`INSERT INTO kb_owners(kb_id,user_id) VALUES ('a','u')`)
	if !AllowStoredFile(request(), k.FilePath) || !HasActiveFileBinding(request(), k.FilePath) {
		t.Fatal("owner must use an authenticated request")
	}
	if ok, err := CheckPolicy(ctx, "b", policy.AssetDownload); ok || err == nil {
		t.Fatal("missing policy must fail closed")
	}
	check(WithPolicyAction(ctx, policy.AssetDownload), "a", "", false)
	check(ctx, "a", "", true)
	run(`DELETE FROM kb_owners WHERE kb_id='a' AND user_id='u'`)
	run(`DELETE FROM kb_user_grants WHERE kb_id='a' AND user_id='u'`)
	check(request(), "a", policy.AssetPreview, false)
	check(request(), "a", policy.TaskView, false)
	run(`DELETE FROM kb_owners WHERE kb_id='a'`)
	run(`UPDATE kb_permissions SET visibility='all_users' WHERE kb_id='a'`)
	allowAllCtx := WithPolicy(base, PermissionStore{DB: db, AllowAllUsers: func(context.Context) bool { return true }}, policy.KBView)
	if ok, err := CheckPolicy(allowAllCtx, "a", policy.KBView); err != nil || ok {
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

func TestAccessRevocation(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "policy.db"), false, true, &gorm.Config{})
		require.NoError(t, err)
		defer closeDB()
		checkAccessRevocation(t, db)
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("WEKBGO_DOCUMENT_TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("requires initialized disposable PostgreSQL")
		}
		db, err := gorm.Open(postgres.Open(dsn))
		require.NoError(t, err)
		pool, err := db.DB()
		require.NoError(t, err)
		defer pool.Close()
		checkAccessRevocation(t, db)
	})
}

func checkAccessRevocation(t *testing.T, pool *gorm.DB) {
	t.Helper()
	db := pool.Begin()
	defer db.Rollback()
	exec := func(sql string) { t.Helper(); require.NoError(t, db.Exec(sql).Error) }
	exec(`INSERT INTO users(id,username,email,password_hash) VALUES ('u','user','u@example.invalid','x'),('a','owner','a@example.invalid','x'),('b','delegate','b@example.invalid','x');
 INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES ('kb','kb','','');
 INSERT INTO kb_permissions(kb_id,revision,visibility,published) VALUES ('kb',1,'restricted',true);
 INSERT INTO kb_owners(kb_id,user_id) VALUES ('kb','a'),('kb','b');
 INSERT INTO roles(id,code,name,kind,status,assignable_to_key) VALUES ('r','viewer','Viewer','business','active',true);
 INSERT INTO role_permissions(role_id,action) VALUES ('r','kb.view'),('r','search.execute');
 INSERT INTO kb_role_grants(id,kb_id,role_id,mode) VALUES ('grant','kb','r','inherit');
 INSERT INTO user_roles(id,user_id,role_id) VALUES ('ur','u','r');
 INSERT INTO service_accounts(id,name) VALUES ('sa','robot');
 INSERT INTO service_account_roles(id,service_account_id,role_id) VALUES ('sr','sa','r');
 INSERT INTO api_keys(id,key_hash,name,holder_type,holder_id,authorization_status) VALUES (13,'key13','user','user','u','role_bound'),(14,'key14','robot','service_account','sa','role_bound');
 INSERT INTO api_key_roles(id,api_key_id,user_role_id) VALUES ('uk',13,'ur');
 INSERT INTO api_key_roles(id,api_key_id,service_account_role_id) VALUES ('sk',14,'sr')`)
	web := func(id string) context.Context {
		ctx := types.WithCaller(t.Context(), types.Caller{UserID: id})
		return types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalWebUser, ID: id})
	}
	key := func(id uint64, name, holder string, kind types.CredentialHolderType) context.Context {
		ctx := types.WithCaller(t.Context(), types.Caller{KeyID: id})
		ctx = types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalApplication, ID: name})
		return types.WithAPIKeyScope(ctx, types.APIKeyScope{KeyID: id, ScopeType: types.APIKeyScopeApplication, HolderType: kind, HolderID: holder, ActionMode: types.ActionModeRestricted, AllowedActions: types.StringArray{"search.execute"}, KnowledgeBaseIDs: types.StringArray{"kb"}})
	}
	owner, person := web("b"), web("u")
	personal, machine := key(13, "13", "u", types.HolderTypeUser), key(14, "14", "sa", types.HolderTypeServiceAccount)
	check := func(ctx context.Context, want bool) {
		t.Helper()
		ctx = WithPolicy(ctx, PermissionStore{DB: db}, policy.SearchExecute)
		ok, err := CheckPolicy(ctx, "kb", policy.SearchExecute)
		require.NoError(t, err)
		require.Equal(t, want, ok)
	}
	for _, ctx := range []context.Context{owner, person, personal, machine} {
		check(ctx, true)
	}
	exec("DELETE FROM kb_owners WHERE user_id='b'; DELETE FROM kb_role_grants WHERE id='grant'")
	for _, ctx := range []context.Context{owner, person, personal, machine} {
		check(ctx, false)
	}
	exec(`INSERT INTO kb_user_grants(id,kb_id,user_id,permissions) VALUES ('direct','kb','b','["kb.view","search.execute"]')`)
	check(owner, true)
	exec(`DELETE FROM kb_user_grants WHERE id='direct'; INSERT INTO kb_role_grants(id,kb_id,role_id,mode) VALUES('again','kb','r','inherit')`)
	check(owner, false)
	check(machine, true)
	check(personal, true)
	exec(`UPDATE user_roles SET revoked_at=CURRENT_TIMESTAMP WHERE id='ur';
 UPDATE service_account_roles SET revoked_at=CURRENT_TIMESTAMP WHERE id='sr';
 INSERT INTO user_roles(id,user_id,role_id) VALUES('new-ur','u','r');
 INSERT INTO service_account_roles(id,service_account_id,role_id) VALUES('new-sr','sa','r')`)
	check(person, true)
	check(personal, false)
	check(machine, false)
}
