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
	for _, stmt := range []string{
		"CREATE TABLE users(id text,is_active boolean,deleted_at datetime)", "INSERT INTO users VALUES('u',true,NULL)",
		"CREATE TABLE knowledge_bases(id text,deleted_at datetime)", "INSERT INTO knowledge_bases VALUES ('source',NULL)",
		"CREATE TABLE kb_permissions(kb_id text,revision int,settings text)",
		`INSERT INTO kb_permissions VALUES('source',1,'{"revision":1,"visibility":"restricted","members":[{"user_id":"u","role":"owner"}]}')`,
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
	require.NoError(t, db.Exec("INSERT INTO kb_permissions SELECT 'target',revision,settings FROM kb_permissions WHERE kb_id='source'").Error)
	_, err = ResumeTask(context.Background(), db, row, raw)
	require.NoError(t, err)
	require.NoError(t, db.Exec("DELETE FROM kb_permissions WHERE kb_id='target'").Error)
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
	for _, sql := range []string{"CREATE TABLE users(id text,is_active boolean,deleted_at datetime)", "INSERT INTO users VALUES('u',true,NULL)", "CREATE TABLE kb_permissions(kb_id text,revision int,settings text)", `INSERT INTO kb_permissions VALUES ('a',1,'{"revision":1,"visibility":"restricted","members":[{"user_id":"u","role":"owner"}]}')`} {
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
	require.NoError(t, db.Exec(`UPDATE kb_permissions SET settings='{"revision":1,"visibility":"restricted","members":[{"user_id":"u","role":"editor"},{"user_id":"v","role":"owner"}]}'`).Error)
	require.ErrorIs(t, resume(raw), ErrForbidden)
	row.ID = "next"
	require.ErrorIs(t, RecordTask(ctx, row, []byte(`{"kb_id":"a","task_id":"next","mode":"replace"}`)), ErrForbidden)
	raw = []byte(`{"kb_id":"a","task_id":"next","mode":"append"}`)
	require.NoError(t, RecordTask(ctx, row, raw))
	require.NoError(t, resume(raw))
	require.NoError(t, db.Exec(`UPDATE kb_permissions SET settings='{"revision":1,"visibility":"restricted","members":[{"user_id":"v","role":"owner"}]}'`).Error)
	require.ErrorIs(t, resume(raw), ErrForbidden)
}
