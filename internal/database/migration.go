package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

const schemaVersion = 1

var state struct {
	sync.RWMutex
	ready   bool
	message string
}

func CachedMigrationVersion() (uint, bool, bool) {
	state.RLock()
	defer state.RUnlock()
	return schemaVersion, false, state.ready
}
func CachedMigrationError() string {
	state.RLock()
	defer state.RUnlock()
	return state.message
}

// inspectSchema 在初始化迁移驱动之前执行。驱动本身会创建版本表，不能用于探测未知数据库。
// 扩展拥有的表和函数（例如 ParadeDB 预装的 PostGIS）不属于业务数据。
func inspectSchema(tx *sql.Tx) (bool, error) {
	var empty, marked bool
	err := tx.QueryRow(`WITH objects AS (
      SELECT 'pg_class'::regclass AS classid, oid, relname::text AS name
      FROM pg_class WHERE relnamespace=current_schema()::regnamespace AND relkind IN ('r','p','m','v','f','S')
      UNION ALL SELECT 'pg_proc'::regclass, oid, NULL FROM pg_proc WHERE pronamespace=current_schema()::regnamespace
      UNION ALL SELECT 'pg_type'::regclass, oid, NULL FROM pg_type WHERE typnamespace=current_schema()::regnamespace AND (typtype IN ('d','e','r') OR (typtype='c' AND typrelid IN (SELECT oid FROM pg_class WHERE relkind='c')))
    ), app AS (
      SELECT name FROM objects o WHERE NOT EXISTS (
        SELECT FROM pg_depend d WHERE d.classid=o.classid AND d.objid=o.oid AND d.deptype='e'
      )
    ) SELECT NOT EXISTS (SELECT FROM app), EXISTS(SELECT FROM app WHERE name='wekbgo_schema')`).Scan(&empty, &marked)
	if err != nil || empty {
		return empty, err
	}
	if !marked {
		return false, errors.New("database is not an independent WeKBGo installation, use a new empty database")
	}
	var valid bool
	err = tx.QueryRow(`SELECT (SELECT format FROM wekbgo_schema)='standalone-v1'
        AND (SELECT version=$1 AND NOT dirty FROM schema_migrations)
        AND to_regclass('kb_permissions') IS NOT NULL AND to_regclass('users') IS NOT NULL
        AND to_regclass('knowledge_bases') IS NOT NULL AND to_regclass('api_keys') IS NOT NULL
        AND to_regclass('storage_usage') IS NOT NULL AND to_regclass('task_scopes') IS NOT NULL
        AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='task_scopes' AND column_name='faq_cleanup' AND data_type='jsonb')
        AND (current_setting('app.skip_embedding',true)='true' OR to_regclass('embeddings') IS NOT NULL)`, schemaVersion).Scan(&valid)
	if err != nil {
		return false, fmt.Errorf("cannot verify WeKBGo schema: %w", err)
	}
	if !valid {
		return false, errors.New("incomplete or incompatible WeKBGo schema, refusing to modify database")
	}
	return false, nil
}

func CheckSchema(dsn string) error   { return prepare(dsn, false) }
func RunMigrations(dsn string) error { return prepare(dsn, true) }

func prepare(dsn string, initialize bool) (result error) {
	defer func() {
		state.Lock()
		defer state.Unlock()
		state.ready = result == nil
		state.message = ""
		if result != nil {
			state.message = result.Error()
		}
	}()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// 串行化多个副本首次启动时的预检和建表，专用连接关闭时自动释放锁。
	if _, err = conn.ExecContext(ctx, "SELECT pg_advisory_lock(hashtext(current_database()),hashtext('wekbgo:bootstrap'))"); err != nil {
		return err
	}
	inspect := func() (bool, error) {
		tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return false, err
		}
		defer tx.Rollback()
		return inspectSchema(tx)
	}
	empty, err := inspect()
	if err != nil || !empty {
		return err
	}
	if !initialize {
		return errors.New("empty database: enable AUTO_MIGRATE to initialize WeKBGo")
	}
	// 打开并核实基线文件后才初始化会写入版本表的数据库驱动。
	src, err := iofs.New(os.DirFS("migrations/versioned"), ".")
	if err != nil {
		return fmt.Errorf("open database migrations: %w", err)
	}
	reader, _, err := src.ReadUp(schemaVersion)
	if err != nil {
		src.Close()
		return fmt.Errorf("missing standalone baseline: %w", err)
	}
	if err = reader.Close(); err != nil {
		src.Close()
		return err
	}
	driver, err := postgres.WithConnection(ctx, conn, &postgres.Config{})
	if err != nil {
		src.Close()
		return err
	}
	m, err := migrate.NewWithInstance("iofs", src, "postgres", driver)
	if err != nil {
		src.Close()
		return err
	}
	defer m.Close()
	if err = m.Up(); err != nil {
		return fmt.Errorf("initialize WeKBGo: %w", err)
	}
	if empty, err = inspect(); err != nil {
		return err
	}
	if empty {
		return errors.New("missing WeKBGo schema after initialization")
	}
	return nil
}
