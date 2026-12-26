package service

import (
	"context"
	"testing"

	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestKBCreateInitializesPrivatePolicyAtomically(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&types.KnowledgeBase{}))
	for _, sql := range []string{
		"CREATE TABLE users(id text primary key, is_active boolean, deleted_at datetime)",
		"CREATE TABLE kb_permissions(kb_id text primary key, revision int, visibility text, published boolean)",
		"CREATE TABLE kb_owners(kb_id text, user_id text, granted_by text, primary key(kb_id, user_id))",
		"INSERT INTO users VALUES ('alice',1,NULL),('bob',1,NULL),('carol',1,NULL),('disabled',0,NULL),('foreign',1,NULL)",
	} {
		require.NoError(t, db.Exec(sql).Error)
	}
	repo := repository.NewKnowledgeBaseRepository(db)
	defaultID := "local-7"
	resolver := NewStorageBackendService(&storageInstanceRepo{rows: map[string]*types.StorageBackend{defaultID: {ID: defaultID, Status: types.StorageBackendStatusActive, Provider: "local"}}}, defaultStorageDB(t, defaultID))
	svc := &knowledgeBaseService{repo: repo, storageResolver: resolver}
	ctx := context.Background()
	check := func(id string, owners ...string) {
		t.Helper()
		var row struct {
			Revision   int64
			Visibility string
			Published  bool
		}
		require.NoError(t, db.Table("kb_permissions").Select("revision, visibility, published").Where("kb_id=?", id).Take(&row).Error)
		require.Equal(t, int64(1), row.Revision)
		require.Equal(t, "restricted", row.Visibility)
		require.False(t, row.Published)
		var actualOwners []string
		require.NoError(t, db.Table("kb_owners").Where("kb_id=?", id).Order("user_id").Pluck("user_id", &actualOwners).Error)
		require.Equal(t, owners, actualOwners)
	}
	kb, err := svc.CreateKnowledgeBase(context.WithValue(ctx, types.UserIDContextKey, "alice"), &types.KnowledgeBase{ID: "source", Name: "文档", CreatorID: "foreign"})
	require.NoError(t, err)
	require.Equal(t, "alice", kb.CreatorID)
	require.Equal(t, defaultID, *kb.StorageBackendID)
	require.Equal(t, "local", kb.GetStorageProvider())
	check("source", "alice")
	_, err = svc.CreateKnowledgeBase(ctx, &types.KnowledgeBase{ID: "no-identity", CreatorID: "alice"})
	require.Error(t, err)
	require.NoError(t, db.Exec("CREATE TABLE api_keys(id INTEGER PRIMARY KEY, owner_id TEXT, holder_user_id TEXT, holder_type TEXT, holder_id TEXT, authorization_status TEXT, scope_type TEXT, capabilities TEXT, revoked_at datetime, expires_at datetime, deleted_at datetime)").Error)
	require.NoError(t, db.Exec(`INSERT INTO api_keys VALUES(25,'bob','bob','user','bob','role_bound','application','["manage_kbs"]',NULL,NULL,NULL)`).Error)
	machine := types.WithAPIKeyScope(ctx, types.APIKeyScope{KeyID: 25, ScopeType: types.APIKeyScopeApplication, Capabilities: types.StringArray{"manage_kbs"}, KnowledgeBaseIDs: types.StringArray{"source"}})
	_, err = svc.CreateKnowledgeBase(machine, &types.KnowledgeBase{ID: "machine", Name: "任务", CreatorID: "alice"})
	require.NoError(t, err)
	check("machine", "bob")
	require.NoError(t, db.Exec("UPDATE kb_permissions SET visibility='all_users', published=1 WHERE kb_id='source'").Error)
	copyCtx := repository.WithCopySource(context.WithValue(ctx, types.UserIDContextKey, "bob"), "source")
	require.NoError(t, repo.CreateKnowledgeBase(copyCtx, &types.KnowledgeBase{ID: "copy", CreatorID: "bob"}))
	check("copy", "bob")
	require.ErrorIs(t, repo.CreateKnowledgeBase(repository.WithCopySource(copyCtx, "missing"), &types.KnowledgeBase{ID: "cross", CreatorID: "foreign"}), gorm.ErrRecordNotFound)
	for _, uid := range []string{"disabled", "missing"} {
		require.Error(t, repo.CreateKnowledgeBase(context.WithValue(ctx, types.UserIDContextKey, uid), &types.KnowledgeBase{ID: uid, CreatorID: uid}))
	}
	require.Error(t, repo.CreateKnowledgeBase(ctx, &types.KnowledgeBase{ID: "orphan"}))
	require.NoError(t, db.Exec("CREATE TRIGGER fail_policy BEFORE INSERT ON kb_permissions BEGIN SELECT RAISE(ABORT,'拒绝写入'); END").Error)
	require.ErrorContains(t, repo.CreateKnowledgeBase(context.WithValue(ctx, types.UserIDContextKey, "alice"), &types.KnowledgeBase{ID: "rollback", CreatorID: "alice"}), "拒绝写入")
	var count int64
	require.NoError(t, db.Model(&types.KnowledgeBase{}).Count(&count).Error)
	require.Equal(t, int64(3), count)
}
