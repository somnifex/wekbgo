package database

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"

	_ "github.com/lib/pq"
)

//go:embed schema.sql
var schemaSQL string

// inspectSchema 只接受空库或当前安装结构。PostgreSQL 扩展自带的对象不属于应用数据。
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
	if err != nil {
		return false, err
	}
	if empty {
		return true, nil
	}
	if !marked {
		return false, errors.New("database is not an independent WeKBGo installation, use a new empty database")
	}
	var (
		format       string
		baseValid    bool
		channelValid bool
		roleValid    bool
	)
	err = tx.QueryRow(`SELECT
        (SELECT format FROM wekbgo_schema),
        (to_regclass('kb_permissions') IS NOT NULL AND to_regclass('mcp_endpoints') IS NOT NULL AND to_regclass('users') IS NOT NULL
         AND to_regclass('knowledge_bases') IS NOT NULL AND to_regclass('api_keys') IS NOT NULL
         AND to_regclass('storage_usage') IS NOT NULL AND to_regclass('task_scopes') IS NOT NULL
         AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='task_scopes' AND column_name='faq_cleanup' AND data_type='jsonb')
         AND (current_setting('app.skip_embedding',true)='true' OR to_regclass('embeddings') IS NOT NULL)),
        (to_regclass('model_channels') IS NOT NULL
         AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='models' AND column_name='channel_id' AND is_nullable='NO')),
        (to_regclass('role_management_scopes') IS NOT NULL AND to_regclass('roles') IS NOT NULL AND to_regclass('role_permissions') IS NOT NULL
         AND to_regclass('user_roles') IS NOT NULL AND to_regclass('kb_role_grants') IS NOT NULL
         AND to_regclass('kb_user_grants') IS NOT NULL AND to_regclass('kb_owners') IS NOT NULL
         AND to_regclass('service_accounts') IS NOT NULL AND to_regclass('service_account_roles') IS NOT NULL
         AND to_regclass('api_key_roles') IS NOT NULL AND to_regclass('mcp_endpoint_roles') IS NOT NULL)`).Scan(&format, &baseValid, &channelValid, &roleValid)
	if err != nil {
		return false, fmt.Errorf("cannot verify WeKBGo schema: %w", err)
	}
	if format != "standalone-v2" || !baseValid || !channelValid || !roleValid {
		return false, errors.New("incompatible WeKBGo schema, use a new empty database")
	}
	return false, nil
}

// PrepareSchema 在同一事务中串行检查、建表和复核。失败时不留下半套表结构。
func PrepareSchema(dsn string, initialize bool) error {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(current_database()),hashtext('wekbgo:bootstrap'))"); err != nil {
		return err
	}
	empty, err := inspectSchema(tx)
	if err != nil {
		return err
	}
	if empty {
		if !initialize {
			return errors.New("empty database: enable AUTO_INIT_DB to initialize WeKBGo")
		}
		if _, err := tx.Exec(schemaSQL); err != nil {
			return fmt.Errorf("initialize WeKBGo: %w", err)
		}
		if empty, err = inspectSchema(tx); err != nil {
			return err
		} else if empty {
			return errors.New("missing WeKBGo schema after initialization")
		}
	}
	return tx.Commit()
}
