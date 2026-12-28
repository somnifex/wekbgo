package database

import (
	"database/sql"
	_ "embed"
	"errors"
)

//go:embed kb_favorites_postgres.sql
var favoritePostgresSQL string

//go:embed kb_favorites_sqlite.sql
var favoriteSQLiteSQL string

// 旧表只在成功合并后移除，以免重启时恢复用户已经取消的收藏。
func prepareKBFavorites(tx *sql.Tx, dialect string, initialize bool) error {
	query := `SELECT EXISTS (SELECT FROM pg_class WHERE relnamespace=current_schema()::regnamespace AND relname='user_kb_pins' AND relkind='r'),
 EXISTS (SELECT FROM pg_class WHERE relnamespace=current_schema()::regnamespace AND relname='user_resource_favorites' AND relkind='r')`
	script := favoritePostgresSQL
	if dialect == "sqlite" {
		query = `SELECT EXISTS (SELECT 1 FROM main.sqlite_schema WHERE name='user_kb_pins' AND type='table'),
 EXISTS (SELECT 1 FROM main.sqlite_schema WHERE name='user_resource_favorites' AND type='table')`
		script = favoriteSQLiteSQL
	}
	var pins, favorites bool
	if err := tx.QueryRow(query).Scan(&pins, &favorites); err != nil {
		return err
	}
	if !favorites {
		return errors.New("missing user_resource_favorites")
	}
	if !pins {
		return nil
	}
	if !initialize {
		return errors.New("user_kb_pins requires migration with AUTO_INIT_DB or the offline kb_favorites SQL script")
	}
	_, err := tx.Exec(script)
	return err
}
