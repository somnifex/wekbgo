package database

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSQLiteUnwritableDirectory(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0500))
	t.Cleanup(func() { require.NoError(t, os.Chmod(dir, 0700)) })
	if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0600); err == nil {
		t.Skip("directory remains writable on this filesystem or account")
	} else {
		require.ErrorIs(t, err, os.ErrPermission)
	}
	path := filepath.Join(dir, "partial.db")
	_, closeDB, err := OpenSQLite(path, false, true, &gorm.Config{})
	if closeDB != nil {
		defer closeDB()
	}
	require.Error(t, err)
	require.NoFileExists(t, path)
}

func TestSQLiteLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db space", "主库.db")
	_, _, err := OpenSQLite(path, false, false, &gorm.Config{})
	require.Error(t, err)
	require.NoFileExists(t, path)
	db, closeDB, err := OpenSQLite(path, false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	pool := db.ConnPool.(*sqlitePool)
	require.Equal(t, 1, pool.Stats().MaxOpenConnections)
	require.Same(t, pool.reader, pool.route(" select 1"))
	require.Same(t, pool.DB, pool.route("SELECT 1;DELETE FROM users"))
	require.Same(t, pool.DB, pool.route("UPDATE users SET is_active=true RETURNING id"))
	_, err = pool.reader.Exec("DELETE FROM users")
	require.Error(t, err)
	checkStorageAndScopes(t, pool.DB)
	checkDocumentFeatures(t, pool.DB)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("UPDATE model_catalog_configs SET version=10").Error; err != nil {
			return err
		}
		var version int
		if err := tx.Raw("SELECT version FROM model_catalog_configs").Scan(&version).Error; err != nil {
			return err
		}
		require.Equal(t, 10, version)
		if err := db.Raw("SELECT version FROM model_catalog_configs").Scan(&version).Error; err != nil {
			return err
		}
		require.Zero(t, version)
		return nil
	}))
	require.NoError(t, closeDB())
	require.Error(t, pool.Ping())
	require.Error(t, pool.reader.Ping())
	uri := (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(path), "/")}).String()
	// An operator may deliberately use rollback journals on an existing DB.
	conn, err := sql.Open("sqlite3", uri)
	require.NoError(t, err)
	defer conn.Close()
	var mode string
	require.NoError(t, conn.QueryRow("PRAGMA journal_mode=DELETE").Scan(&mode))
	require.Equal(t, "delete", mode)
	require.NoError(t, conn.Close())
	checked, closeAgain, err := OpenSQLite(uri, false, false, &gorm.Config{})
	require.NoError(t, err)
	defer closeAgain()
	require.NoError(t, checked.Raw("PRAGMA journal_mode").Scan(&mode).Error)
	require.Equal(t, "delete", mode)
	require.NoError(t, closeAgain())
	_, _, err = OpenSQLite(uri+"?mode=ro", false, true, &gorm.Config{})
	require.Error(t, err)
}

func TestSQLiteSearchBuildAndModelUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	db, closeDB, err := OpenSQLite(path, false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	var fts bool
	require.NoError(t, db.Raw("SELECT sqlite_compileoption_used('ENABLE_FTS5')").Scan(&fts).Error)
	require.NoError(t, db.Exec("UPDATE model_catalog_configs SET version=9; DROP TABLE model_circuits").Error)
	require.NoError(t, closeDB())
	for range 2 {
		_, _, err = OpenSQLite(path, false, false, &gorm.Config{})
		require.ErrorContains(t, err, "model_circuits")
	}
	for _, init := range []bool{true, true, false} {
		db, closeDB, err = OpenSQLite(path, false, init, &gorm.Config{})
		require.NoError(t, err)
		var version int
		require.NoError(t, db.Raw("SELECT version FROM model_catalog_configs").Scan(&version).Error)
		require.Equal(t, 9, version)
		require.NoError(t, closeDB())
	}
	_, closeDB, err = OpenSQLite(path, true, false, &gorm.Config{})
	if !fts {
		require.ErrorContains(t, err, "sqlite_fts5")
		return
	}
	require.NoError(t, err)
	require.NoError(t, closeDB())
}

func TestSQLiteExplicitTimeOffsets(t *testing.T) {
	db, closeDB, err := OpenSQLite(":memory:", false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	pool, err := db.DB()
	require.NoError(t, err)
	tx, err := pool.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`CREATE TEMP TABLE events(at datetime);INSERT INTO events VALUES ('2026-12-31 09:00:00.123456789+08:00'),('2026-12-31T01:00:00Z'),('2026-12-31 09:00:00')`)
	require.NoError(t, err)
	for range 2 {
		require.NoError(t, normalizeTimeColumn(tx, "events", "at"))
	}
	var joined string
	require.NoError(t, tx.QueryRow("SELECT group_concat(at,'|' ORDER BY rowid) FROM events").Scan(&joined))
	require.Equal(t, "2026-12-31 01:00:00.123456789+00:00|2026-12-31 01:00:00+00:00|2026-12-31 09:00:00", joined)
}

func TestSQLiteForeignAndIncomplete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.db")
	foreign, err := sql.Open("sqlite3", path)
	require.NoError(t, err)
	_, err = foreign.Exec("CREATE TABLE personal(id int)")
	require.NoError(t, err)
	require.NoError(t, foreign.Close())
	_, _, err = OpenSQLite(path, false, true, &gorm.Config{})
	require.ErrorContains(t, err, "independent")
	path = filepath.Join(t.TempDir(), "kb.db")
	db, closeDB, err := OpenSQLite(path, false, true, &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec("DROP TRIGGER document_features_edit").Error)
	require.NoError(t, closeDB())
	_, _, err = OpenSQLite(path, false, false, &gorm.Config{})
	require.ErrorContains(t, err, "document_features_edit")
}

func TestSQLiteTriggers(t *testing.T) {
	db, closeDB, err := OpenSQLite(":memory:", false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	require.NoError(t, db.Exec(`INSERT INTO users(id,username,email,password_hash) VALUES ('a','a','a@test','x'), ('b','b','b@test','x');
 INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES('kb','test','','');
 INSERT INTO kb_permissions(kb_id,revision) VALUES('kb',1);
 INSERT INTO kb_owners(kb_id,user_id) VALUES ('kb','a'),('kb','b');
 UPDATE users SET is_active=false WHERE id='a';
 INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status) VALUES('k','kb','file','title','file','completed');
 INSERT INTO chunks(id,knowledge_base_id,knowledge_id,content,chunk_index,start_at,end_at,seq_id,image_info) VALUES('c','kb','k','text',0,0,4,1,'[{"url":"image","attrs":{"attrs":{"a":1}}}]');
 UPDATE knowledge_document_features SET revision='ok';UPDATE chunks SET content='edit' WHERE id='c'`).Error)
	var ok bool
	require.NoError(t, db.Raw(`SELECT (SELECT revision='' FROM knowledge_document_features) AND (SELECT image_key='image' AND attrs->>'a'=1 FROM chunk_images) AND (SELECT revision=2 FROM kb_permissions)`).Scan(&ok).Error)
	require.True(t, ok)
	require.ErrorContains(t, db.Exec("DELETE FROM users WHERE id='b'").Error, "last knowledge base ownership")
	require.NoError(t, db.Exec("UPDATE chunks SET deleted_at=CURRENT_TIMESTAMP").Error)
	var count int
	require.NoError(t, db.Raw("SELECT count(*) FROM chunk_images").Scan(&count).Error)
	require.Zero(t, count)
}
func TestPostgresDSNs(t *testing.T) {
	t.Setenv("PGSSLSNI", "")
	t.Setenv("DB_PASSWORD", "@:/?#")
	t.Setenv("DB_HOST", "::1")
	t.Setenv("DB_PORT", "5432")
	for _, mode := range []string{"disable", "require", "verify-ca", "verify-full"} {
		t.Setenv("DB_SSLMODE", mode)
		app, install, err := PostgresDSNs(false)
		require.NoError(t, err)
		u, err := url.Parse(app)
		require.NoError(t, err)
		pw, _ := u.User.Password()
		require.Equal(t, "@:/?#", pw)
		require.Equal(t, mode, u.Query().Get("sslmode"))
		require.NotContains(t, app, "sslsni")
		require.NotContains(t, app, "skip_embedding")
		require.Contains(t, install, "skip_embedding")
		if mode == "verify-ca" {
			require.Contains(t, install, "sslsni=0")
		}
	}
	t.Setenv("DB_SSLMODE", "invalid")
	_, _, err := PostgresDSNs(true)
	require.Error(t, err)
}

func TestSQLiteConcurrentInstall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concurrent.db")
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, closeDB, err := OpenSQLite(path, false, true, &gorm.Config{})
			if err == nil {
				err = closeDB()
			}
			results <- err
		}()
	}
	close(start)
	first, second := <-results, <-results
	require.NoError(t, first)
	require.NoError(t, second)
	db, closeDB, err := OpenSQLite(path, false, false, &gorm.Config{})
	require.NoError(t, err)
	var rows int
	require.NoError(t, db.Raw("SELECT count(*) FROM wekbgo_schema").Scan(&rows).Error)
	require.Equal(t, 1, rows)
	require.NoError(t, db.Exec("UPDATE wekbgo_schema SET document_updates=99").Error)
	require.NoError(t, closeDB())
	for _, initialize := range []bool{false, true} {
		_, _, err = OpenSQLite(path, false, initialize, &gorm.Config{})
		require.ErrorContains(t, err, "unsupported")
	}
	conn, err := sql.Open("sqlite3", path+"?mode=ro")
	require.NoError(t, err)
	defer conn.Close()
	var version int
	require.NoError(t, conn.QueryRow("SELECT document_updates FROM wekbgo_schema").Scan(&version))
	require.Equal(t, 99, version)
}
