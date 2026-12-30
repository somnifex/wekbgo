package access

import (
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAssociationTaskRechecksUserAndTargets(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&TaskScope{}))
	initAccessTestSchema(t, db)
	for _, stmt := range []string{
		"INSERT INTO users(id,username,is_active,is_system_admin,deleted_at) VALUES('u','u',true,false,NULL)",
		"INSERT INTO knowledge_bases VALUES ('source',NULL)",
		"INSERT INTO kb_permissions(kb_id,revision,visibility,published) VALUES('source',1,'restricted',false)",
		"INSERT INTO kb_owners(kb_id,user_id) VALUES('source','u')",
	} {
		require.NoError(t, db.Exec(stmt).Error)
	}
	ctx := types.WithPrincipalAuthSource(libraryContext("u", "source"), types.AuthSourceWeb)
	ctx.Value(policyKey{}).(*requestPolicy).store.DB = db
	run := types.AssociationRun{ID: "run", KB: "source", Creator: "u", Mode: "full", Targets: "graph,wiki", Config: "test"}
	task, raw := AssociationScope(run)
	for _, source := range []string{types.AuthSourceApplicationKey, types.AuthSourceAPIPlatformKey, types.AuthSourceMCPEndpoint, types.AuthSourceEmbed} {
		require.ErrorIs(t, RecordTaskTx(types.WithPrincipalAuthSource(ctx, source), db, task, raw), ErrForbidden)
	}
	require.NoError(t, RecordTaskTx(ctx, db, task, raw))
	_, err = ResumeTask(t.Context(), db, task, raw)
	require.NoError(t, err)
	altered := run
	altered.Targets = "wiki"
	_, changed := AssociationScope(altered)
	_, err = ResumeTask(t.Context(), db, task, changed)
	require.ErrorIs(t, err, ErrForbidden)
	other := task
	other.SourceID = "other"
	_, err = ResumeTask(t.Context(), db, other, raw)
	require.ErrorIs(t, err, ErrForbidden)
	require.NoError(t, db.Exec("UPDATE users SET is_active=false WHERE id='u'").Error)
	_, err = ResumeTask(t.Context(), db, task, raw)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.NoError(t, db.Exec("UPDATE users SET is_active=true WHERE id='u'").Error)
	require.NoError(t, db.Exec("DELETE FROM kb_owners WHERE user_id='u'").Error)
	_, err = ResumeTask(t.Context(), db, task, raw)
	require.ErrorIs(t, err, ErrForbidden)
}
