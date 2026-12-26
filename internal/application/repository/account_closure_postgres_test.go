package repository

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestCloseAccountPostgres(t *testing.T) {
	raw := os.Getenv("WEKBGO_CLOSURE_TEST_POSTGRES_DSN")
	if raw == "" {
		t.Skip("requires a disposable initialized PostgreSQL database")
	}
	schema := "closure_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	dsn, err := url.Parse(raw)
	require.NoError(t, err)
	q := dsn.Query()
	q.Set("search_path", schema)
	dsn.RawQuery = q.Encode()
	db, err := gorm.Open(postgres.Open(dsn.String()), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	defer pool.Close()
	exec := func(s string) { t.Helper(); require.NoError(t, db.Exec(s).Error) }
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	for _, table := range []string{"users", "auth_tokens", "api_keys", "kb_permissions", "knowledge_bases", "knowledges", "user_kb_pins", "user_resource_favorites", "audit_logs", "kb_owners", "kb_user_grants", "user_roles", "api_key_roles", "mcp_endpoints", "mcp_endpoint_roles"} {
		exec("CREATE TABLE " + table + " (LIKE public." + table + " INCLUDING ALL)")
	}
	exec(`CREATE TRIGGER kb_revoke_user AFTER UPDATE OF is_active,deleted_at ON users FOR EACH ROW WHEN (old.is_active AND old.deleted_at IS NULL AND (NOT new.is_active OR new.deleted_at IS NOT NULL)) EXECUTE FUNCTION public.kb_revoke_user()`)
	exec(`INSERT INTO users(id,username,email,password_hash,is_system_admin) VALUES ('a','alice','a@example.com','x',true),('b','bob','b@example.com','x',false),('c','carol','c@example.com','x',false)`)
	exec(`INSERT INTO auth_tokens(id,user_id,token,token_type,expires_at) SELECT id,id,id,'access_token',now()+interval '1 hour' FROM users`)
	exec(`INSERT INTO auth_tokens(id,user_id,token,token_type,expires_at) VALUES ('refresh','a','other','refresh_token',now()+interval '1 hour')`)
	exec(`INSERT INTO api_keys(id,key_hash,name,capabilities,owner_id,holder_user_id,holder_id) VALUES (10,'hash','automation','["manage_kbs"]','a','a','a')`)
	exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES ('lib','Library','','')`)
	exec(`INSERT INTO knowledges(id,knowledge_base_id,type,title,source) VALUES ('doc','lib','file','title','file')`)
	exec("INSERT INTO kb_permissions(kb_id,revision) VALUES ('lib',1)")
	exec("INSERT INTO kb_owners(kb_id,user_id) VALUES ('lib','a')")
	exec(`INSERT INTO user_kb_pins(user_id,kb_id) VALUES ('a','lib'),('b','lib')`)
	exec(`INSERT INTO user_resource_favorites(user_id,resource_type,resource_id) VALUES ('a','kb','lib')`)
	ctx := context.Background()
	repo := NewUserRepository(db)
	for _, id := range []string{"a", "b", "c"} {
		u, err := repo.GetUserByID(ctx, id)
		require.NoError(t, err)
		require.NoError(t, repo.SaveClosureProof(ctx, u, id, "proof"))
	}
	closeUser := func(id string) error {
		return repo.CloseAccount(ctx, types.AccountClosure{UserID: id, SessionID: id, Proof: "proof"})
	}
	count := func(table string, n int64) {
		t.Helper()
		var got int64
		require.NoError(t, db.Raw("SELECT count(*) FROM "+table).Scan(&got).Error)
		require.Equal(t, n, got, table)
	}
	require.ErrorIs(t, repo.CloseAccount(ctx, types.AccountClosure{UserID: "a", SessionID: "b", Proof: "proof"}), types.ErrReauthentication)
	var blockers *types.ClosureBlockers
	require.ErrorAs(t, closeUser("a"), &blockers)
	require.True(t, blockers.LastAdmin)
	require.Equal(t, []string{"lib"}, blockers.KnowledgeBases)
	require.Empty(t, blockers.APIKeys)
	exec("UPDATE users SET is_system_admin=true WHERE id='b'")
	exec("UPDATE kb_permissions SET revision=2")
	exec("INSERT INTO kb_owners(kb_id,user_id) VALUES ('lib','b'),('lib','c')")
	exec("ALTER TABLE audit_logs ADD CONSTRAINT reject_audit CHECK (action<>'account.close')")
	require.ErrorContains(t, closeUser("a"), "reject_audit")
	count("users WHERE is_active", 3)
	count("user_kb_pins", 2)
	count("auth_tokens WHERE is_revoked", 0)
	count("kb_permissions WHERE revision=2", 1)
	exec("ALTER TABLE audit_logs DROP CONSTRAINT reject_audit")
	require.NoError(t, closeUser("a"))
	require.ErrorIs(t, closeUser("a"), types.ErrReauthentication)
	count("users WHERE deleted_at IS NOT NULL AND password_hash='' AND NOT is_active", 1)
	count("auth_tokens WHERE is_revoked", 2)
	count("user_kb_pins", 1)
	count("user_resource_favorites", 0)
	count("kb_permissions WHERE revision=3", 1)
	count("audit_logs", 1)
	count("api_keys WHERE owner_id IS NULL AND revoked_at IS NOT NULL AND authorization_status='revoked'", 1)
	exec(`INSERT INTO users(id,username,email,password_hash,is_system_admin) VALUES ('new','alice','a@example.com','x',true)`)
	results := make(chan error, 2)
	for _, id := range []string{"b", "c"} {
		go func(uid string) { results <- closeUser(uid) }(id)
	}
	var successful int
	for range 2 {
		if err := <-results; err == nil {
			successful++
		} else {
			require.True(t, errors.As(err, &blockers), "%v", err)
			require.Equal(t, []string{"lib"}, blockers.KnowledgeBases)
		}
	}
	require.Equal(t, 1, successful)
	count("knowledges", 1)
	count("knowledge_bases", 1)
	count("kb_permissions WHERE revision=4", 1)
	count("kb_owners", 1)
}
