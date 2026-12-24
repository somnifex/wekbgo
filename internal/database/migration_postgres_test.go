package database

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStandaloneBaseline(t *testing.T) {
	root := sqliteRepoRoot(t)
	files, err := os.ReadDir(root + "/migrations/versioned")
	require.NoError(t, err)
	for _, file := range files {
		body, err := os.ReadFile(root + "/migrations/versioned/" + file.Name())
		require.NoError(t, err)
		for _, legacy := range []string{"tenant", "workspace", "organizations", "kb_shares"} {
			require.NotContains(t, strings.ToLower(string(body)), legacy, file.Name())
		}
	}
}

func TestPostgresStandalone(t *testing.T) {
	dsn := os.Getenv("WEKBGO_MIGRATION_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set WEKBGO_MIGRATION_TEST_POSTGRES_DSN to a disposable database")
	}
	chdirAndRestore(t, sqliteRepoRoot(t))
	require.NoError(t, RunMigrations(dsn))
	require.NoError(t, RunMigrations(dsn))
	require.NoError(t, CheckSchema(dsn))
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM information_schema.columns
      WHERE table_schema='public' AND (column_name ~ '(tenant|workspace)' OR table_name ~ '(tenant|workspace|organization|kb_shares)')`).Scan(&n))
	require.Zero(t, n)
	var embeddings bool
	require.NoError(t, db.QueryRow("SELECT to_regclass('embeddings') IS NOT NULL").Scan(&embeddings))
	require.Equal(t, !strings.Contains(dsn, "skip_embedding=true"), embeddings)
	if embeddings {
		require.NoError(t, db.QueryRow(`select count(*) from pg_indexes where tablename='embeddings' and (indexdef like '%USING hnsw%' or indexdef like '%USING bm25%')`).Scan(&n))
		require.Equal(t, 4, n)
	}
	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO users(id,username,email,password_hash) VALUES ('alice','alice','a@test','x'), ('bob','bob','b@test','x');
      INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES ('lib','Library','','');
      INSERT INTO kb_permissions(kb_id,revision,settings) VALUES ('lib',1,'{"members":[{"user_id":"alice","role":"owner"},{"user_id":"bob","role":"owner"}],"revision":1}');
      UPDATE users SET is_active=false WHERE id='alice';
      UPDATE users SET is_active=true WHERE id='alice';`)
	require.NoError(t, err)
	var members string
	require.NoError(t, tx.QueryRow(`SELECT revision, settings->'members' FROM kb_permissions WHERE kb_id='lib'`).Scan(&n, &members))
	require.Equal(t, 2, n)
	require.JSONEq(t, `[{"user_id":"bob","role":"owner"}]`, members)
	_, err = tx.Exec("UPDATE users SET deleted_at=now() WHERE id='bob'")
	require.ErrorContains(t, err, "last knowledge base ownership")
}

func TestRejectUnrecognizedSchema(t *testing.T) {
	dsn := os.Getenv("WEKBGO_MIGRATION_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set WEKBGO_MIGRATION_TEST_POSTGRES_DSN to a disposable database")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	for _, c := range []struct{ name, sql string }{
		{"empty", ""},
		{"unexpected", "create table existing_data(id int)"},
		{"legacy", "create table tenants(id int); create table schema_migrations(version bigint, dirty boolean); insert into schema_migrations values(137,false)"},
		{"wrong_format", "create table wekbgo_schema(format text); insert into wekbgo_schema values('unknown')"},
		{"dirty", "create table wekbgo_schema(format text); insert into wekbgo_schema values('standalone-v1'); create table schema_migrations(version bigint,dirty boolean); insert into schema_migrations values(1,true)"},
		{"future", "create table wekbgo_schema(format text); insert into wekbgo_schema values('standalone-v1'); create table schema_migrations(version bigint,dirty boolean); insert into schema_migrations values(99,false)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tx, err := db.Begin()
			require.NoError(t, err)
			defer tx.Rollback()
			_, err = tx.Exec("CREATE SCHEMA check_baseline; SET LOCAL search_path=check_baseline; " + c.sql)
			require.NoError(t, err)
			empty, err := inspectSchema(tx)
			if c.name == "empty" {
				require.NoError(t, err)
				require.True(t, empty)
			} else {
				require.Error(t, err)
			}
		})
	}
}

func TestPostgresStorageAndApplicationScopes(t *testing.T) {
	dsn := os.Getenv("WEKBGO_MIGRATION_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL database")
	}
	chdirAndRestore(t, sqliteRepoRoot(t))
	require.NoError(t, RunMigrations(dsn))
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	exec := func(q string) { t.Helper(); _, err := tx.Exec(q); require.NoError(t, err) }
	exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES ('scope-check','scope-check','','');
 INSERT INTO api_keys(name,key_hash,knowledge_base_ids) VALUES ('single','scope-check-single','["scope-check"]'),('multiple','scope-check-multi','["scope-check","remaining"]');
 INSERT INTO mcp_endpoints(name,knowledge_base_ids) VALUES('scope-check','["scope-check"]');
 UPDATE knowledge_bases SET deleted_at=now() WHERE id='scope-check'`)
	var valid bool
	require.NoError(t, tx.QueryRow(`SELECT (SELECT revoked_at IS NOT NULL FROM api_keys WHERE key_hash='scope-check-single')
 AND (SELECT revoked_at IS NULL AND knowledge_base_ids='["remaining"]' FROM api_keys WHERE key_hash='scope-check-multi')
 AND (SELECT NOT enabled AND knowledge_base_ids='[]' FROM mcp_endpoints WHERE name='scope-check')`).Scan(&valid))
	require.True(t, valid)
	exec(`INSERT INTO system_settings(key,value,value_type,category) VALUES('storage.quota_mb','1','int','storage') ON CONFLICT (key) DO UPDATE SET value='1';
 INSERT INTO resources(id,handle,storage_backend_id,provider,physical_path,location_hash,size) VALUES('scope-file','scope-file','local','local','sample','scope-file',600000);
 INSERT INTO knowledges(id,knowledge_base_id,type,title,source,storage_size) VALUES('scope-doc','scope-check','manual','title','manual',120000);
 UPDATE knowledges SET storage_size=400000 WHERE id='scope-doc'; SAVEPOINT quota_check`)
	_, err = tx.Exec(`UPDATE knowledges SET storage_size=500000 WHERE id='scope-doc'`)
	require.ErrorContains(t, err, "Storage quota exceeded")
	exec("ROLLBACK TO quota_check")
	assertUsage := func(files, index int64) {
		t.Helper()
		var usedFiles, usedIndex int64
		require.NoError(t, tx.QueryRow("SELECT object_bytes,index_bytes FROM storage_usage").Scan(&usedFiles, &usedIndex))
		require.Equal(t, files, usedFiles)
		require.Equal(t, index, usedIndex)
	}
	assertUsage(600000, 400000)
	exec(`UPDATE resources SET deleted_at=now() WHERE id='scope-file'; DELETE FROM resources WHERE id='scope-file'`)
	assertUsage(0, 400000)
	exec(`DELETE FROM knowledges WHERE id='scope-doc'`)
	assertUsage(0, 0)
}
