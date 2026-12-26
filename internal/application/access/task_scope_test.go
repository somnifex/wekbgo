package access

import (
	"context"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestDurableTaskScope(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&TaskScope{}))
	initAccessTestSchema(t, db)
	for _, stmt := range []string{
		`INSERT INTO users(id,username,is_active,is_system_admin,deleted_at) VALUES('u','u',true,false,NULL)`,
		`INSERT INTO knowledge_bases VALUES ('source',NULL)`,
		`INSERT INTO kb_permissions(kb_id,revision,visibility,published) VALUES('source',1,'restricted',false)`,
		`INSERT INTO kb_owners(kb_id,user_id) VALUES('source','u')`,
	} {
		require.NoError(t, db.Exec(stmt).Error)
	}
	ctx := libraryContext("u", "source")
	ctx.Value(policyKey{}).(*requestPolicy).store.DB = db
	src, dst := &types.KnowledgeBase{ID: "source"}, &types.KnowledgeBase{ID: "target", CreatorID: "u"}
	grant, err := ResolveKB(ctx, src, types.KBRead)
	require.NoError(t, err)
	ctx, err = WithKBTransfer(grant.Context(ctx), src, dst, KBTransferClone, "job", true)
	require.NoError(t, err)
	row := TaskScope{ID: "job", Kind: types.TypeKBClone, SourceID: src.ID, TargetID: dst.ID, CreateTarget: true}
	raw := []byte("request")
	require.NoError(t, RecordTask(ctx, row, raw))
	require.Error(t, RecordTask(ctx, row, raw))
	require.True(t, CheckTaskProgress(ctx, "job", row.Kind, src.ID, dst.ID))
	require.False(t, CheckTaskProgress(ctx, "job", row.Kind, src.ID, "other"))
	other := libraryContext("another", "source")
	other.Value(policyKey{}).(*requestPolicy).store.DB = db
	require.False(t, CheckTaskProgress(other, "job", row.Kind, src.ID, dst.ID))
	worker, err := ResumeTask(context.Background(), db, row, raw)
	require.NoError(t, err)
	uid, _ := types.UserIDFromContext(worker)
	require.Equal(t, "u", uid)
	require.False(t, authenticatedRequest(worker))
	require.True(t, IsRecordedTask(context.Background(), db, row, raw))
	require.False(t, IsRecordedTask(context.Background(), db, row, []byte("modified")))
	_, err = ResumeTask(context.Background(), db, row, []byte("modified"))
	require.Error(t, err)
	require.NoError(t, db.Exec("INSERT INTO knowledge_bases VALUES ('target',NULL)").Error)
	_, err = ResumeTask(context.Background(), db, row, raw)
	require.ErrorIs(t, err, ErrForbidden)
	require.NoError(t, db.Exec("INSERT INTO kb_permissions(kb_id,revision,visibility,published) VALUES ('target',1,'restricted',false)").Error)
	require.NoError(t, db.Exec("INSERT INTO kb_owners(kb_id,user_id) VALUES ('target','u')").Error)
	_, err = ResumeTask(context.Background(), db, row, raw)
	require.NoError(t, err)
	require.NoError(t, db.Exec("DELETE FROM kb_permissions WHERE kb_id='target'").Error)
	require.NoError(t, db.Exec("DELETE FROM kb_owners WHERE kb_id='target'").Error)
	_, err = ResumeTask(context.Background(), db, row, raw)
	require.ErrorIs(t, err, ErrForbidden)
	require.NoError(t, db.Exec("DELETE FROM knowledge_bases WHERE id='target'").Error)
	require.NoError(t, db.Exec("DELETE FROM kb_permissions").Error)
	_, err = ResumeTask(context.Background(), db, row, raw)
	require.Error(t, err)
}

func TestFAQModesRequireCurrentGrantsAndBoundPayload(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&TaskScope{}))
	initAccessTestSchema(t, db)
	for _, sql := range []string{
		`INSERT INTO users(id,username,is_active,is_system_admin,deleted_at) VALUES('u','u',true,false,NULL)`,
		`INSERT INTO kb_permissions(kb_id,revision,visibility,published) VALUES ('a',1,'restricted',false)`,
		`INSERT INTO kb_owners(kb_id,user_id) VALUES ('a','u')`,
	} {
		require.NoError(t, db.Exec(sql).Error)
	}
	ctx := libraryContext("u", "a")
	ctx.Value(policyKey{}).(*requestPolicy).store.DB = db
	grant, err := ResolveKB(ctx, &types.KnowledgeBase{ID: "a"}, types.KBWrite)
	require.NoError(t, err)
	ctx = grant.Context(ctx)
	row := TaskScope{ID: "job", Kind: types.TypeFAQImport, SourceID: "a"}
	raw := []byte(`{"kb_id":"a","task_id":"job","mode":"replace"}`)
	require.ErrorIs(t, RecordTask(ctx, row, []byte(`{"kb_id":"a","task_id":"job","mode":"other"}`)), ErrForbidden)
	require.NoError(t, RecordTask(ctx, row, raw))
	resume := func(data []byte) error { _, err := ResumeTask(context.Background(), db, row, data); return err }
	require.NoError(t, resume(raw))
	require.ErrorIs(t, resume(append(raw, ' ')), ErrForbidden)
	require.NoError(t, db.Exec(`DELETE FROM kb_owners WHERE kb_id='a' AND user_id='u'`).Error)
	require.NoError(t, db.Exec(`INSERT INTO kb_owners(kb_id,user_id) VALUES ('a','v')`).Error)
	require.NoError(t, db.Exec(`INSERT INTO kb_user_grants(id,kb_id,user_id,permissions) VALUES ('ug1','a','u','["kb.view","content.edit"]')`).Error)
	require.ErrorIs(t, resume(raw), ErrForbidden)
	row.ID = "next"
	require.ErrorIs(t, RecordTask(ctx, row, []byte(`{"kb_id":"a","task_id":"next","mode":"replace"}`)), ErrForbidden)
	raw = []byte(`{"kb_id":"a","task_id":"next","mode":"append"}`)
	require.NoError(t, RecordTask(ctx, row, raw))
	require.NoError(t, resume(raw))
	require.NoError(t, db.Exec(`DELETE FROM kb_user_grants WHERE kb_id='a' AND user_id='u'`).Error)
	require.ErrorIs(t, resume(raw), ErrForbidden)
}
