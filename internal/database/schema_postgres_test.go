package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestStandaloneBaseline(t *testing.T) {
	for _, legacy := range []string{"tenant", "workspace", "organizations", "kb_shares", "schema_migrations"} {
		require.NotContains(t, strings.ToLower(schemaSQL), legacy)
	}
}

func TestPostgresStandalone(t *testing.T) {
	dsn := os.Getenv("WEKBGO_SCHEMA_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set WEKBGO_SCHEMA_TEST_POSTGRES_DSN to a disposable database")
	}
	require.NoError(t, PrepareSchema(dsn, true))
	require.NoError(t, PrepareSchema(dsn, true))
	require.NoError(t, PrepareSchema(dsn, false))
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	var n int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM information_schema.columns
      WHERE table_schema='public' AND (column_name ~ '(tenant|workspace)' OR table_name ~ '(tenant|workspace|organization|kb_shares)')`).Scan(&n))
	require.Zero(t, n)
	require.NoError(t, db.QueryRow("SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='kb_permissions' AND column_name='settings'").Scan(&n))
	require.Zero(t, n)
	var embeddings bool
	require.NoError(t, db.QueryRow("SELECT to_regclass('embeddings') IS NOT NULL").Scan(&embeddings))
	var skip bool
	require.NoError(t, db.QueryRow("SELECT coalesce(current_setting('app.skip_embedding', true),'false')::boolean").Scan(&skip))
	require.Equal(t, !skip, embeddings)
	if embeddings {
		require.NoError(t, db.QueryRow(`select count(*) from pg_indexes where tablename='embeddings' and (indexdef like '%USING hnsw%' or indexdef like '%USING bm25%')`).Scan(&n))
		require.Equal(t, 4, n)
	} else {
		t.Run("check_builtin_search", func(t *testing.T) {
			check, err := db.Begin()
			require.NoError(t, err)
			defer check.Rollback()
			_, err = check.Exec("SET LOCAL app.skip_embedding='false'")
			require.NoError(t, err)
			require.ErrorContains(t, preparePostgresSearch(check, false), "vector, pg_search")
		})
	}
	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO users(id,username,email,password_hash) VALUES ('alice','alice','a@test','x'), ('bob','bob','b@test','x');
      INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES ('lib','Library','','');
      INSERT INTO kb_permissions(kb_id,revision) VALUES ('lib',1);
      INSERT INTO kb_owners(kb_id,user_id) VALUES ('lib','alice'),('lib','bob');
      UPDATE users SET is_active=false WHERE id='alice';
      UPDATE users SET is_active=true WHERE id='alice';`)
	require.NoError(t, err)
	var members string
	require.NoError(t, tx.QueryRow(`SELECT revision, (SELECT json_agg(user_id) FROM kb_owners WHERE kb_id='lib') FROM kb_permissions WHERE kb_id='lib'`).Scan(&n, &members))
	require.Equal(t, 2, n)
	require.JSONEq(t, `["bob"]`, members)
	_, err = tx.Exec("UPDATE users SET deleted_at=now() WHERE id='bob'")
	require.ErrorContains(t, err, "last knowledge base ownership")
}

func TestDocumentSchemaRejectsIncompleteInstall(t *testing.T) {
	dsn := os.Getenv("WEKBGO_SCHEMA_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL database")
	}
	require.NoError(t, PrepareSchema(dsn, true))
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	for _, statement := range []string{"DROP INDEX idx_document_exact", "ALTER TABLE chunks DISABLE TRIGGER document_features_edit", "ALTER TABLE knowledge_versions DROP COLUMN image_paths", "ALTER TABLE knowledge_update_candidates DROP COLUMN block_pairs"} {
		t.Run(statement, func(t *testing.T) {
			tx, err := db.Begin()
			require.NoError(t, err)
			defer tx.Rollback()
			_, err = tx.Exec(statement)
			require.NoError(t, err)
			require.Error(t, verifyDocumentSchema(tx))
		})
	}
	require.NoError(t, PrepareSchema(dsn, false))
}

func TestRejectUnrecognizedSchema(t *testing.T) {
	dsn := os.Getenv("WEKBGO_SCHEMA_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set WEKBGO_SCHEMA_TEST_POSTGRES_DSN to a disposable database")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	for _, c := range []struct{ name, sql string }{
		{"empty", ""},
		{"unexpected", "create table existing_data(id int)"},
		{"legacy", "create table wekbgo_schema(format text); insert into wekbgo_schema values('standalone-v1')"},
		{"incomplete", "create table wekbgo_schema(format text); insert into wekbgo_schema values('standalone-v2')"},
		{"future", "create table wekbgo_schema(format text); insert into wekbgo_schema values('standalone-v99')"},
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
	dsn := os.Getenv("WEKBGO_SCHEMA_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL database")
	}
	require.NoError(t, PrepareSchema(dsn, true))
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	checkStorageAndScopes(t, db)
	checkDocumentFeatures(t, db)
}

func checkStorageAndScopes(t *testing.T, db *sql.DB) {
	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	exec := func(q string) { t.Helper(); _, err := tx.Exec(q); require.NoError(t, err) }
	exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES ('scope-check','scope-check','','');
 INSERT INTO api_keys(name,key_hash,knowledge_base_ids) VALUES ('single','scope-check-single','["scope-check"]'),('multiple','scope-check-multi','["scope-check","remaining"]');
 INSERT INTO mcp_endpoints(name,knowledge_base_ids) VALUES('scope-check','["scope-check"]');
 UPDATE knowledge_bases SET deleted_at=CURRENT_TIMESTAMP WHERE id='scope-check'`)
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
	exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES('scope-target','scope-target','','');
 INSERT INTO chunks(id,knowledge_base_id,knowledge_id,chunk_type,content,chunk_index,start_at,end_at,seq_id,is_enabled,image_info)
 VALUES('scope-chunk','scope-check','scope-doc','text','image',0,0,5,920001,true,'[{"url":"old"}]');
 UPDATE chunks SET image_info='[{"url":"new"},{"original_url":"copy"}]' WHERE id='scope-chunk';
 UPDATE knowledges SET knowledge_base_id='scope-target' WHERE id='scope-doc';
 UPDATE chunks SET knowledge_base_id='scope-target' WHERE id='scope-chunk'`)
	assertImages := func(want int) {
		t.Helper()
		var total, matched int
		require.NoError(t, tx.QueryRow(`SELECT count(*),count(CASE WHEN knowledge_base_id='scope-target' AND image_key IN ('new','copy') THEN 1 END) FROM chunk_images WHERE chunk_id='scope-chunk'`).Scan(&total, &matched))
		require.Equal(t, want, total)
		require.Equal(t, want, matched)
	}
	assertImages(2)
	assertUsage(600000, 400000)
	exec(`UPDATE chunks SET deleted_at=CURRENT_TIMESTAMP WHERE id='scope-chunk';
 UPDATE knowledges SET deleted_at=CURRENT_TIMESTAMP WHERE id='scope-doc';
 UPDATE resources SET deleted_at=CURRENT_TIMESTAMP WHERE id='scope-file'`)
	assertImages(0)
	assertUsage(0, 0)
	exec(`UPDATE resources SET deleted_at=NULL WHERE id='scope-file';
 UPDATE knowledges SET deleted_at=NULL WHERE id='scope-doc';
 UPDATE chunks SET deleted_at=NULL WHERE id='scope-chunk'; SAVEPOINT transfer_check`)
	assertImages(2)
	assertUsage(600000, 400000)
	_, err = tx.Exec("UPDATE resources SET storage_backend_id='another',size=700000 WHERE id='scope-file'")
	require.ErrorContains(t, err, "Storage quota exceeded")
	exec("ROLLBACK TO transfer_check")
	var backend string
	require.NoError(t, tx.QueryRow("SELECT storage_backend_id FROM resources WHERE id='scope-file'").Scan(&backend))
	require.Equal(t, "local", backend)
	assertUsage(600000, 400000)
	exec("DELETE FROM chunks WHERE id='scope-chunk'")
	assertImages(0)
	exec(`UPDATE resources SET deleted_at=CURRENT_TIMESTAMP WHERE id='scope-file'; DELETE FROM resources WHERE id='scope-file'`)
	assertUsage(0, 400000)
	exec(`DELETE FROM knowledges WHERE id='scope-doc'`)
	assertUsage(0, 0)
}

func TestPostgresDocumentUpgrade(t *testing.T) {
	db, u := isolatedPostgres(t)
	q := u.Query()
	q.Set("options", "-c app.skip_embedding=true")
	u.RawQuery = q.Encode()
	dsn := u.String()
	require.NoError(t, PrepareSchema(dsn, true))
	exec := func(query string) {
		t.Helper()
		_, err := db.Exec(query)
		require.NoError(t, err)
	}
	exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES('docs','docs','','');
 INSERT INTO knowledge_detection_batches(knowledge_base_id,initiator_id,client_id,threshold) VALUES('docs','user','client',78);
 UPDATE model_catalog_configs SET version=7,overlay='{"providers":{}}';
 ALTER TABLE model_catalog_configs DROP COLUMN standalone;
 ALTER TABLE wekbgo_schema DROP COLUMN document_updates;
 DROP TABLE model_circuits`)
	for _, change := range []string{"", "UPDATE wekbgo_schema SET document_updates=0", "UPDATE wekbgo_schema SET document_updates=1"} {
		if change != "" {
			exec(change)
		}
		exec("DROP INDEX idx_detection_due")
		require.Error(t, PrepareSchema(dsn, false))
		for _, init := range []bool{true, true, false} {
			require.NoError(t, PrepareSchema(dsn, init))
			var valid bool
			require.NoError(t, db.QueryRow(`SELECT (SELECT document_updates=2 FROM wekbgo_schema)
 AND (SELECT threshold=78 FROM knowledge_detection_batches WHERE client_id='client')
 AND (SELECT version=7 AND overlay::jsonb='{"providers":{}}'::jsonb FROM model_catalog_configs)
 AND to_regclass(current_schema() || '.embeddings') IS NULL`).Scan(&valid))
			require.True(t, valid)
		}
	}
	exec("DROP TABLE model_circuits")
	require.ErrorContains(t, PrepareSchema(dsn, false), "model_circuits")
	require.NoError(t, PrepareSchema(dsn, true))
	exec("UPDATE wekbgo_schema SET document_updates=99")
	for _, init := range []bool{false, true} {
		require.ErrorContains(t, PrepareSchema(dsn, init), "unsupported document schema version")
	}
}

func TestBusinessColumnsAcrossDrivers(t *testing.T) {
	pg, u := isolatedPostgres(t)
	require.NoError(t, PrepareSchema(u.String(), true))
	local, closeDB, err := OpenSQLite(filepath.Join(t.TempDir(), "fields.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	columns := func(db *sql.DB, query string) []string {
		t.Helper()
		rows, err := db.Query(query)
		require.NoError(t, err)
		defer rows.Close()
		var fields []string
		for rows.Next() {
			var field string
			require.NoError(t, rows.Scan(&field))
			fields = append(fields, field)
		}
		require.NoError(t, rows.Err())
		return fields
	}
	server := columns(pg, `SELECT c.table_name||'.'||c.column_name FROM information_schema.columns c
 JOIN information_schema.tables t USING(table_schema,table_name)
 WHERE c.table_schema=current_schema() AND t.table_type='BASE TABLE' AND c.table_name<>'embeddings'`)
	embedded := columns(local.ConnPool.(*sqlitePool).DB, `SELECT m.name||'.'||p.name FROM sqlite_schema m, pragma_table_info(m.name) p
 WHERE m.type='table' AND m.name NOT LIKE 'sqlite_%'`)
	require.NotEmpty(t, server)
	// SQLite records a one-time timestamp conversion on its schema row.
	require.ElementsMatch(t, append(server, "wekbgo_schema.utc_times"), embedded)
	t.Logf("%d business columns", len(server))
	compareColumnRules(t, pg, local.ConnPool.(*sqlitePool).DB)
}

func compareColumnRules(t *testing.T, pg, sqlite *sql.DB) {
	t.Helper()
	type rule struct {
		required bool
		pk       int
		value    string
	}
	read := func(db *sql.DB, query string) map[string]rule {
		t.Helper()
		rows, err := db.Query(query)
		require.NoError(t, err)
		defer rows.Close()
		out := map[string]rule{}
		for rows.Next() {
			var key string
			var r rule
			require.NoError(t, rows.Scan(&key, &r.required, &r.pk, &r.value))
			r.value, _, _ = strings.Cut(r.value, "::")
			switch {
			case strings.HasPrefix(r.value, "nextval("):
				r.value = "sequence"
			case strings.Contains(r.value, "randomblob(") || r.value == "uuid_generate_v4()" || r.value == "(uuid_generate_v4())":
				r.value = "uuid"
			case r.value == "FALSE" || r.value == "TRUE":
				r.value = strings.ToLower(r.value)
			case r.value == "now()":
				r.value = "CURRENT_TIMESTAMP"
			}
			out[key] = r
		}
		require.NoError(t, rows.Err())
		return out
	}
	server := read(pg, `SELECT c.table_name||'.'||c.column_name,c.is_nullable='NO',COALESCE(k.ordinal_position,0),COALESCE(c.column_default,'')
 FROM information_schema.columns c JOIN information_schema.tables t USING(table_schema,table_name)
 LEFT JOIN (SELECT u.* FROM information_schema.key_column_usage u JOIN information_schema.table_constraints tc
 USING(constraint_schema,constraint_name,table_schema,table_name) WHERE tc.constraint_type='PRIMARY KEY') k
 USING(table_schema,table_name,column_name)
 WHERE c.table_schema=current_schema() AND t.table_type='BASE TABLE' AND c.table_name<>'embeddings'`)
	embedded := read(sqlite, `SELECT m.name||'.'||p.name,p."notnull" OR (p.pk=1 AND p.type='INTEGER'),p.pk,
 CASE WHEN p.type='INTEGER' AND p.pk=1 AND m.sql LIKE '%AUTOINCREMENT%' THEN 'sequence' ELSE COALESCE(p.dflt_value,'') END
 FROM sqlite_schema m,pragma_table_info(m.name) p WHERE m.type='table' AND m.name NOT LIKE 'sqlite_%'`)
	for key, r := range server {
		got := embedded[key]
		// SQLite assigns non-key sequences in the writer transaction and stores
		// image paths as JSON. PostgreSQL uses sequences and a text array.
		switch key {
		case "chunks.seq_id", "knowledge_tags.seq_id":
			require.Equal(t, "sequence", r.value, key)
			r.value = ""
		case "knowledge_versions.image_paths":
			require.Equal(t, "'{}'", r.value, key)
			r.value = "'[]'"
		}
		if r != got {
			t.Errorf("rule %s PG=%+v SQLite=%+v", key, r, got)
		}
	}
}

func checkDocumentFeatures(t *testing.T, db *sql.DB) {
	t.Helper()
	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	exec := func(statement string) {
		t.Helper()
		_, err := tx.Exec(statement)
		require.NoError(t, err)
	}
	exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES('feature-kb','features','','');
 INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status,file_path) VALUES('feature-doc','feature-kb','file','title','file','completed','first');
 INSERT INTO chunks(id,knowledge_base_id,knowledge_id,content,chunk_type,chunk_index,start_at,end_at,seq_id,is_enabled) VALUES('feature-chunk','feature-kb','feature-doc','text','text',0,0,4,910011,true);
 UPDATE knowledge_document_features SET revision='original' WHERE knowledge_id='feature-doc'`)
	check := func(expected string) {
		t.Helper()
		var rev string
		require.NoError(t, tx.QueryRow("SELECT revision FROM knowledge_document_features WHERE knowledge_id='feature-doc'").Scan(&rev))
		require.Equal(t, expected, rev)
	}
	// The similarity signature describes the whole document, including disabled chunks.
	exec("UPDATE chunks SET is_enabled=false WHERE id='feature-chunk'")
	check("original")
	exec("UPDATE chunks SET is_enabled=true WHERE id='feature-chunk'")
	exec("UPDATE knowledges SET title='renamed' WHERE id='feature-doc'")
	check("original")
	for _, statement := range []string{
		"UPDATE chunks SET content='replacement' WHERE id='feature-chunk'",
		"UPDATE chunks SET content_revision=content_revision+1 WHERE id='feature-chunk'",
		"UPDATE chunks SET deleted_at=CURRENT_TIMESTAMP WHERE id='feature-chunk'",
		"UPDATE knowledges SET file_path='moved' WHERE id='feature-doc'",
	} {
		exec("SAVEPOINT before_change")
		exec(statement)
		check("")
		exec("ROLLBACK TO before_change")
		check("original")
		exec("RELEASE before_change")
	}
}
