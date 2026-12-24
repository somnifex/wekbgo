package access

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestPermissionStoreRequiresOwnerAndCommitsAuditWithRevision(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&types.KnowledgeBase{}, &types.AuditLog{}))
	for _, sql := range []string{
		"CREATE TABLE users(id text,username text,is_active bool,deleted_at datetime)",
		"CREATE TABLE api_keys(id int,name text,scope_type text,revoked_at datetime,expires_at datetime,knowledge_base_ids text)",
		"CREATE TABLE mcp_endpoints(id text,name text,enabled bool,deleted_at datetime,knowledge_base_ids text)",
		"CREATE TABLE kb_permissions(kb_id text primary key,revision int,settings text,updated_at datetime)",
		"INSERT INTO users VALUES('a','Alice',1,NULL),('b','Bob',1,NULL)",
	} {
		require.NoError(t, db.Exec(sql).Error)
	}
	require.NoError(t, db.Create(&types.KnowledgeBase{ID: "kb", CreatorID: "a"}).Error)
	store := PermissionStore{DB: db}
	require.NoError(t, db.Exec(`INSERT INTO api_keys VALUES (1,'in','application',NULL,NULL,'["kb"]'),(2,'other','application',NULL,NULL,'["hidden"]'),(3,'empty','application',NULL,NULL,'[]'),(4,'revoked','application',CURRENT_TIMESTAMP,NULL,'["kb"]')`).Error)
	require.NoError(t, db.Exec(`INSERT INTO mcp_endpoints VALUES ('active','allowed',true,NULL,'["kb"]'),('disabled','hidden',false,NULL,'["kb"]')`).Error)
	cs, err := candidates(db, "kb", []string{"a", "b"})
	require.NoError(t, err)
	require.Len(t, cs, 4)
	require.Equal(t, "1", cs[0].ID)
	require.Equal(t, "active", cs[1].ID)
	actor := func(uid string) context.Context {
		return types.WithCaller(context.Background(), types.Caller{UserID: uid})
	}
	a, b := actor("a"), actor("b")
	conf := InitialSettings([]string{"b"})
	_, _, err = store.Configure(a, "kb", &conf)
	require.Error(t, err)
	payload, err := json.Marshal(conf)
	require.NoError(t, err)
	require.NoError(t, db.Exec("INSERT INTO kb_permissions VALUES('kb',1,?,NULL)", string(payload)).Error)
	_, _, err = store.Configure(a, "kb", &conf)
	require.ErrorIs(t, err, ErrForbidden)
	_, visible, err := store.Configure(b, "kb", nil)
	require.NoError(t, err)
	require.Len(t, visible, 3)
	matches, err := store.SearchMembers(b, "kb", "ali")
	require.NoError(t, err)
	require.Len(t, matches, 1)
	require.Equal(t, "a", matches[0].ID)
	_, err = store.SearchMembers(a, "kb", "ali")
	require.ErrorIs(t, err, ErrForbidden)
	matches, err = store.SearchMembers(b, "kb", "%")
	require.NoError(t, err)
	require.Empty(t, matches)
	empty := InitialSettings(nil)
	_, _, err = store.Configure(b, "kb", &empty)
	require.Error(t, err)
	conf.Published = true
	saved, _, err := store.Configure(b, "kb", &conf)
	require.NoError(t, err)
	require.Equal(t, int64(2), saved.Revision)
	_, _, err = store.Configure(b, "kb", &conf)
	require.ErrorIs(t, err, ErrRevision)
	var logs []types.AuditLog
	require.NoError(t, db.Find(&logs).Error)
	require.Len(t, logs, 1)
	require.Equal(t, "b", logs[0].ActorUserID)
	require.Equal(t, "kb.permissions.update", string(logs[0].Action))
	require.NoError(t, db.Exec("CREATE TRIGGER reject_audit BEFORE INSERT ON audit_logs BEGIN SELECT RAISE(ABORT,'审计失败'); END").Error)
	saved.Published = false
	_, _, err = store.Configure(b, "kb", &saved)
	require.ErrorContains(t, err, "审计失败")
	current, _, err := store.Configure(b, "kb", nil)
	require.NoError(t, err)
	require.Equal(t, int64(2), current.Revision)
	require.True(t, current.Published)
}

func TestPausedVisibilityAndInactiveBindings(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&types.KnowledgeBase{}, &types.AuditLog{}))
	for _, stmt := range []string{
		"CREATE TABLE users(id text,username text,is_active bool,deleted_at datetime)", "INSERT INTO users VALUES ('u','User',1,NULL)",
		"CREATE TABLE api_keys(id int,name text,scope_type text,revoked_at datetime,expires_at datetime,knowledge_base_ids text)",
		"CREATE TABLE mcp_endpoints(id text,name text,enabled bool,deleted_at datetime,knowledge_base_ids text)",
		"CREATE TABLE kb_permissions(kb_id text primary key,revision int,settings text,updated_at datetime)",
		`INSERT INTO api_keys VALUES (2,'revoked','application',CURRENT_TIMESTAMP,NULL,'["a"]'),(3,'expired','application',NULL,'2020-01-01','["a"]')`,
		`INSERT INTO mcp_endpoints VALUES ('m','Paused',false,NULL,'["a"]')`,
	} {
		require.NoError(t, db.Exec(stmt).Error)
	}
	require.NoError(t, db.Create(&types.KnowledgeBase{ID: "a", CreatorID: "u"}).Error)
	settings := InitialSettings([]string{"u"})
	settings.Visibility = "all_users"
	settings.Integrations = []KBIntegration{{Kind: "api_key", ID: "2", Level: "read"}, {Kind: "api_key", ID: "3", Level: "read"}, {Kind: "application", ID: "m", Level: "read"}, {Kind: "application", ID: "unknown", Level: "read"}}
	raw, err := json.Marshal(settings)
	require.NoError(t, err)
	require.NoError(t, db.Exec("INSERT INTO kb_permissions VALUES ('a',1,?,NULL)", string(raw)).Error)
	store := PermissionStore{DB: db}
	ctx := types.WithCaller(context.Background(), types.Caller{UserID: "u"})
	current, cs, err := store.Configure(ctx, "a", nil)
	require.NoError(t, err)
	status := map[string]string{}
	for _, c := range cs {
		status[c.ID] = c.Status
	}
	require.Equal(t, map[string]string{"2": "revoked", "3": "expired", "m": "disabled", "unknown": "removed", "u": "active"}, status)
	current.Integrations[0].Level = "maintain"
	_, _, err = store.Configure(ctx, "a", &current)
	require.Error(t, err)
	current.Integrations = current.Integrations[1:]
	current.Published = true
	current, _, err = store.Configure(ctx, "a", &current)
	require.NoError(t, err)
	current.Visibility = "restricted"
	current.Integrations = nil
	current, _, err = store.Configure(ctx, "a", &current)
	require.NoError(t, err)
	current.Visibility = "all_users"
	_, _, err = store.Configure(ctx, "a", &current)
	require.Error(t, err)
}
