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
		"CREATE TABLE tenant_members(user_id text,tenant_id int,status text,deleted_at datetime)",
		"CREATE TABLE tenant_api_keys(id int,name text,tenant_id int,scope_type text,revoked_at datetime,expires_at datetime)",
		"CREATE TABLE mcp_endpoints(id text,name text,tenant_id int,enabled bool,deleted_at datetime)",
		"CREATE TABLE kb_permissions(kb_id text primary key,tenant_id int,revision int,settings text,updated_at datetime)",
		"INSERT INTO users VALUES('a','Alice',1,NULL),('b','Bob',1,NULL)",
		"INSERT INTO tenant_members VALUES('a',7,'active',NULL),('b',7,'active',NULL)",
	} {
		require.NoError(t, db.Exec(sql).Error)
	}
	require.NoError(t, db.Create(&types.KnowledgeBase{ID: "kb", TenantID: 7, CreatorID: "a"}).Error)
	store := PermissionStore{DB: db}
	actor := func(uid string) context.Context {
		return types.WithCaller(context.Background(), types.Caller{UserID: uid, TenantID: 7, Role: types.TenantRoleAdmin})
	}
	a, b := actor("a"), actor("b")
	conf := InitialSettings([]string{"b"})
	_, _, err = store.Configure(a, "kb", &conf)
	require.Error(t, err)
	payload, err := json.Marshal(conf)
	require.NoError(t, err)
	require.NoError(t, db.Exec("INSERT INTO kb_permissions VALUES('kb',7,1,?,NULL)", string(payload)).Error)
	_, _, err = store.Configure(a, "kb", &conf)
	require.ErrorIs(t, err, ErrForbidden)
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
