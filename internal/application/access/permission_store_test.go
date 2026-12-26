package access

import (
	"context"
	"testing"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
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
	initAccessTestSchema(t, db)
	require.NoError(t, db.Exec(`INSERT INTO users(id,username,is_active,deleted_at) VALUES('a','Alice',1,NULL),('b','Bob',1,NULL)`).Error)
	require.NoError(t, db.Create(&types.KnowledgeBase{ID: "kb", CreatorID: "a"}).Error)
	store := PermissionStore{DB: db}
	actor := func(uid string) context.Context {
		ctx := types.WithCaller(context.Background(), types.Caller{UserID: uid})
		ctx = types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalWebUser, ID: uid})
		return WithPolicy(ctx, store, policy.MemberManage)
	}
	a, b := actor("a"), actor("b")
	conf := Settings{Revision: 1, Visibility: "restricted"}
	_, _, err = store.Configure(a, "kb", &conf)
	require.Error(t, err)
	require.NoError(t, db.Exec(`INSERT INTO kb_permissions(kb_id,revision,visibility,published) VALUES('kb',1,'restricted',false)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO kb_owners(kb_id,user_id) VALUES('kb','b')`).Error)
	_, _, err = store.Configure(a, "kb", &conf)
	require.ErrorIs(t, err, ErrForbidden)
	_, _, err = store.Configure(b, "kb", nil)
	require.NoError(t, err)
	matches, err := store.SearchMembers(b, "kb", "ali")
	require.NoError(t, err)
	require.Len(t, matches, 1)
	require.Equal(t, "a", matches[0].ID)
	_, err = store.SearchMembers(a, "kb", "ali")
	require.ErrorIs(t, err, ErrForbidden)
	matches, err = store.SearchMembers(b, "kb", "%")
	require.NoError(t, err)
	require.Empty(t, matches)
	invalid := Settings{Revision: 1, Visibility: "invalid"}
	_, _, err = store.Configure(b, "kb", &invalid)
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

func TestAllUsersVisibilityGate(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&types.KnowledgeBase{}, &types.AuditLog{}))
	initAccessTestSchema(t, db)
	require.NoError(t, db.Exec(`INSERT INTO users(id,username,is_active,deleted_at) VALUES ('u','User',1,NULL)`).Error)
	require.NoError(t, db.Create(&types.KnowledgeBase{ID: "a", CreatorID: "u"}).Error)
	require.NoError(t, db.Exec(`INSERT INTO kb_permissions(kb_id,revision,visibility,published) VALUES ('a',1,'all_users',false)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO kb_owners(kb_id,user_id) VALUES ('a','u')`).Error)
	store := PermissionStore{DB: db}
	ctx := types.WithCaller(context.Background(), types.Caller{UserID: "u"})
	ctx = types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalWebUser, ID: "u"})
	ctx = WithPolicy(ctx, store, policy.MemberManage)
	current, _, err := store.Configure(ctx, "a", nil)
	require.NoError(t, err)
	current.Published = true
	current, _, err = store.Configure(ctx, "a", &current)
	require.NoError(t, err)
	current.Visibility = "restricted"
	current, _, err = store.Configure(ctx, "a", &current)
	require.NoError(t, err)
	current.Visibility = "all_users"
	_, _, err = store.Configure(ctx, "a", &current)
	require.Error(t, err)
}
