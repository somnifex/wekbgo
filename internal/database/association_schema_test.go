package database

import (
	"database/sql"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"path/filepath"
	"testing"
)

func TestAssociationSQLite(t *testing.T) {
	db, closeDB, err := OpenSQLite(filepath.Join(t.TempDir(), "build.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	pool := db.ConnPool.(*sqlitePool).DB
	checkAssociationChanges(t, pool, func() error { return prepareSQLite(pool, true) })
}
func TestAssociationPostgres(t *testing.T) {
	db, url := isolatedPostgres(t)
	prepare := func() error { return PrepareSchema(url.String(), true) }
	require.NoError(t, prepare())
	checkAssociationChanges(t, db, prepare)
}
func checkAssociationChanges(t *testing.T, db *sql.DB, prepare func() error) {
	exec := func(q string) { t.Helper(); _, err := db.Exec(q); require.NoError(t, err) }
	count := func(q string, n int) {
		t.Helper()
		var got int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+q).Scan(&got))
		require.Equal(t, n, got, q)
	}
	exec("INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES('a','A','',''),('b','B','','')")
	exec("INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status) VALUES('doc','a','manual','old','','completed')")
	count("association_changes WHERE kb='a'", 2)
	count("association_runs", 0)
	exec(`INSERT INTO wiki_pages(id,knowledge_base_id,slug,source_refs) VALUES('p','a','concept/a','["doc|old"]')`)
	count("association_dependencies WHERE NOT stale", 1)
	exec("UPDATE knowledges SET file_hash='rev2' WHERE id='doc'")
	exec("UPDATE wiki_pages SET source_refs='[]' WHERE id='p'")
	exec("UPDATE knowledges SET title='edited' WHERE id='doc'")
	count("association_dependencies WHERE stale", 1)
	count("association_changes WHERE kb='a'", 3)
	exec("DELETE FROM association_changes")
	exec("INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status) VALUES('copy','b','manual','old','','completed')")
	count("association_changes WHERE kb='a'", 0)
	count("association_changes WHERE kb='b'", 2)
	exec("UPDATE knowledges SET knowledge_base_id='b' WHERE id='doc'")
	count("association_changes WHERE kb='a'", 2)
	count("association_changes WHERE kb='b'", 4)
	require.NoError(t, prepare())
	count("association_dependencies WHERE stale", 1)
	count("association_changes", 6)
	count("association_runs", 0)
}
