package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestSQLiteKBFavorites(t *testing.T) {
	db, closeDB, err := OpenSQLite(filepath.Join(t.TempDir(), "favorites.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	pool := db.ConnPool.(*sqlitePool).DB
	checkKBFavoritesUpgrade(t, pool, "datetime", func(init bool) error { return prepareSQLite(pool, init) })
}

func TestPostgresKBFavorites(t *testing.T) {
	db, u := isolatedPostgres(t)
	prepare := func(init bool) error { return PrepareSchema(u.String(), init) }
	require.NoError(t, prepare(true))
	checkKBFavoritesUpgrade(t, db, "timestamptz", prepare)
}

func checkKBFavoritesUpgrade(t *testing.T, db *sql.DB, timestamp string, prepare func(bool) error) {
	t.Helper()
	exec := func(query string) { t.Helper(); _, err := db.Exec(query); require.NoError(t, err) }
	count := func(query string, n int) {
		t.Helper()
		var got int
		require.NoError(t, db.QueryRow("SELECT COUNT(*) FROM "+query).Scan(&got))
		require.Equal(t, n, got, query)
	}
	exec("CREATE TABLE user_kb_pins(user_id text,kb_id text,pinned_at " + timestamp + ", PRIMARY KEY(user_id,kb_id))")
	exec("INSERT INTO user_kb_pins VALUES ('a','one','2025-01-01'),('b','one','2025-01-02'),('b','two',NULL)")
	exec("INSERT INTO user_resource_favorites VALUES ('a','kb','one','2024-01-01'),('b','agent','one','2024-01-02')")
	require.ErrorContains(t, prepare(false), "user_kb_pins")
	require.Error(t, prepare(true))
	count("user_kb_pins", 3)
	count("user_resource_favorites", 2)
	exec("UPDATE user_kb_pins SET pinned_at='2025-01-03' WHERE kb_id='two'")
	require.NoError(t, prepare(true))
	require.NoError(t, prepare(false))
	count("user_resource_favorites", 4)
	count("user_resource_favorites WHERE user_id='a' AND resource_type='kb' AND created_at='2024-01-01'", 1)
	count("user_resource_favorites WHERE user_id='b' AND resource_type='kb' AND resource_id='one' AND created_at='2025-01-02'", 1)
	count("user_resource_favorites WHERE user_id='b' AND resource_type='agent'", 1)
	exec("DELETE FROM user_resource_favorites WHERE resource_id='two'")
	require.NoError(t, prepare(true))
	count("user_resource_favorites", 3)
}
