package preflight

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/somnifex/wekbgo/internal/database"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestRunSQLiteReadOnlyBindingReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preflight.db")
	db, closeDB, err := database.OpenSQLite(path, false, true, &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES
('legacy','legacy','',''),('bound','bound','',''),('missing','missing','','')`).Error)
	require.NoError(t, db.Exec(`INSERT INTO vector_stores(id,name,engine_type,connection_config,index_config)
VALUES('store-1','private label','qdrant','{"api_key":"fixture-secret"}','{}')`).Error)
	require.NoError(t, db.Exec(`UPDATE knowledge_bases SET vector_store_id='store-1' WHERE id='bound'`).Error)
	require.NoError(t, db.Exec(`UPDATE knowledge_bases SET vector_store_id='absent' WHERE id='missing'`).Error)
	require.NoError(t, db.Exec(`INSERT INTO storage_backends(id,name,provider,config) VALUES ('files','private files','local','{"secret":"private-key"}')`).Error)
	require.NoError(t, db.Exec(`UPDATE knowledge_bases SET storage_backend_id='files' WHERE id='bound'`).Error)
	require.NoError(t, db.Exec(`UPDATE knowledge_bases SET storage_backend_id='removed' WHERE id='missing'`).Error)
	require.NoError(t, closeDB())

	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_PATH", path)
	t.Setenv("RETRIEVE_DRIVER", "qdrant")
	t.Setenv("STORAGE_TYPE", "")
	t.Setenv("REDIS_ADDR", "private-queue:6379")
	report, err := Run(context.Background(), true)
	require.NoError(t, err)
	require.Equal(t, []string{"legacy"}, report.LegacyKnowledge)
	require.Len(t, report.Bindings, 2)
	require.Equal(t, StoreBinding{KnowledgeBaseID: "bound", VectorStoreID: "store-1", EngineType: "qdrant", StoreRecordPresent: true}, report.Bindings[0])
	require.Equal(t, StoreBinding{KnowledgeBaseID: "missing", VectorStoreID: "absent", StoreRecordPresent: false}, report.Bindings[1])
	require.Equal(t, []StoreRef{{ID: "__env_qdrant__", EngineType: "qdrant"}}, report.DefaultStores)
	require.Equal(t, "not_checked", report.BackendConnectivity)
	require.Equal(t, "local", report.StorageProvider)
	require.Equal(t, "redis", report.Queue)
	require.Equal(t, "not_checked", report.QueuePersistence)
	require.Equal(t, []StorageBinding{
		{KnowledgeBaseID: "bound", BackendID: "files", Provider: "local", Status: "active"},
		{KnowledgeBaseID: "legacy", Status: "unbound"},
		{KnowledgeBaseID: "missing", BackendID: "removed", Status: "missing"},
	}, report.StorageBindings)
	require.NotEmpty(t, report.Warnings)
	encoded, err := json.Marshal(report)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "fixture-secret")
	require.NotContains(t, string(encoded), "private label")
	require.NotContains(t, string(encoded), "private")

	_, err = Run(context.Background(), false)
	require.ErrorContains(t, err, "operator review")
	readOnly, err := openReadOnly(context.Background(), "sqlite")
	require.NoError(t, err)
	defer readOnly.Close()
	_, err = readOnly.ExecContext(context.Background(), `UPDATE knowledge_bases SET name='changed' WHERE id='legacy'`)
	require.Error(t, err)
	var name string
	require.NoError(t, readOnly.QueryRow(`SELECT name FROM knowledge_bases WHERE id='legacy'`).Scan(&name))
	require.Equal(t, "legacy", name)
}

func TestRunSQLiteMissingFileDoesNotCreateIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_PATH", path)
	_, err := Run(context.Background(), true)
	require.ErrorContains(t, err, "does not exist")
	require.NoFileExists(t, path)
}
