package preflight

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/types"
)

type StoreBinding struct {
	KnowledgeBaseID    string `json:"knowledge_base_id"`
	VectorStoreID      string `json:"vector_store_id,omitempty"`
	EngineType         string `json:"engine_type,omitempty"`
	StoreRecordPresent bool   `json:"store_record_present"`
}

type StoreRef struct {
	ID         string `json:"id"`
	EngineType string `json:"engine_type"`
}

type StorageBinding struct {
	KnowledgeBaseID string `json:"knowledge_base_id"`
	BackendID       string `json:"storage_backend_id,omitempty"`
	Provider        string `json:"provider,omitempty"`
	Status          string `json:"status"`
}

type Report struct {
	DatabaseDriver      string           `json:"database_driver"`
	DefaultRetriever    string           `json:"default_retriever"`
	DefaultCredential   bool             `json:"database_credentials_configured"`
	DefaultStores       []StoreRef       `json:"default_stores"`
	BackendConnectivity string           `json:"backend_connectivity"`
	LegacyKnowledge     []string         `json:"legacy_unbound_knowledge_bases"`
	Bindings            []StoreBinding   `json:"explicit_bindings"`
	StorageProvider     string           `json:"environment_storage_provider"`
	StorageBindings     []StorageBinding `json:"storage_bindings"`
	Queue               string           `json:"queue"`
	QueuePersistence    string           `json:"queue_persistence"`
	Warnings            []string         `json:"warnings"`
}

func Run(ctx context.Context, reportOnly bool) (Report, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	driver := strings.ToLower(strings.TrimSpace(os.Getenv("DB_DRIVER")))
	if driver == "" {
		driver = "postgres"
	}
	db, err := openReadOnly(ctx, driver)
	if err != nil {
		return Report{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Report{}, errors.New("cannot begin read-only preflight transaction")
	}
	defer tx.Rollback()

	report := Report{DatabaseDriver: driver, DefaultRetriever: strings.TrimSpace(os.Getenv("RETRIEVE_DRIVER")),
		DefaultStores: []StoreRef{}, BackendConnectivity: "not_checked", LegacyKnowledge: []string{}, Bindings: []StoreBinding{}, Warnings: []string{}}
	if report.DefaultRetriever == "" {
		report.DefaultRetriever = driver
	}
	report.StorageProvider = strings.TrimSpace(os.Getenv("STORAGE_TYPE"))
	if report.StorageProvider == "" {
		report.StorageProvider = "local"
	}
	report.StorageBindings = []StorageBinding{}
	report.Queue, report.QueuePersistence = "memory", "none"
	if strings.TrimSpace(os.Getenv("REDIS_ADDR")) != "" {
		report.Queue, report.QueuePersistence = "redis", "not_checked"
	}
	report.DefaultCredential = strings.TrimSpace(os.Getenv("DB_USER")) != "" && os.Getenv("DB_PASSWORD") != ""
	for _, store := range types.BuildEnvVectorStores(report.DefaultRetriever, os.Getenv) {
		report.DefaultStores = append(report.DefaultStores, StoreRef{ID: store.ID, EngineType: string(store.EngineType)})
	}
	rows, err := tx.QueryContext(ctx, `SELECT k.id, COALESCE(k.vector_store_id,''), COALESCE(v.engine_type,''), v.id IS NOT NULL,
COALESCE(k.storage_backend_id,''), COALESCE(b.provider,''), COALESCE(b.status,'missing')
FROM knowledge_bases k LEFT JOIN vector_stores v ON v.id=k.vector_store_id AND v.deleted_at IS NULL
LEFT JOIN storage_backends b ON b.id=k.storage_backend_id AND b.deleted_at IS NULL
WHERE k.deleted_at IS NULL ORDER BY k.id`)
	if err != nil {
		return Report{}, errors.New("cannot inspect knowledge base bindings")
	}
	defer rows.Close()
	var missingStore, invalidStorage bool
	for rows.Next() {
		var kb, storeID, engineType string
		var present bool
		var storage StorageBinding
		if err := rows.Scan(&kb, &storeID, &engineType, &present, &storage.BackendID, &storage.Provider, &storage.Status); err != nil {
			return Report{}, errors.New("cannot read knowledge base bindings")
		}
		storage.KnowledgeBaseID = kb
		if storage.BackendID == "" {
			storage.Status = "unbound"
		}
		invalidStorage = invalidStorage || storage.Status != types.StorageBackendStatusActive
		report.StorageBindings = append(report.StorageBindings, storage)
		if storeID == "" {
			report.LegacyKnowledge = append(report.LegacyKnowledge, kb)
			continue
		}
		report.Bindings = append(report.Bindings, StoreBinding{KnowledgeBaseID: kb, VectorStoreID: storeID, EngineType: engineType, StoreRecordPresent: present})
		missingStore = missingStore || !present
	}
	if err := rows.Err(); err != nil {
		return Report{}, errors.New("cannot finish reading knowledge base bindings")
	}
	if invalidStorage {
		report.Warnings = append(report.Warnings, "one or more knowledge bases have unbound, missing or disabled storage")
	}
	if missingStore {
		report.Warnings = append(report.Warnings, "one or more knowledge bases reference a missing vector store")
	}
	if len(report.LegacyKnowledge) > 0 {
		report.Warnings = append(report.Warnings, "unbound knowledge bases use the current default retriever")
	}
	if len(report.Bindings) > 0 {
		report.Warnings = append(report.Warnings, "external vector backend connectivity is not checked")
	}
	if err := tx.Commit(); err != nil {
		return Report{}, errors.New("read-only preflight transaction failed")
	}
	if !reportOnly && len(report.Warnings) > 0 {
		return report, errors.New("preflight found items requiring operator review")
	}
	return report, nil
}

func openReadOnly(ctx context.Context, driver string) (*sql.DB, error) {
	if driver == "sqlite" {
		path := strings.TrimSpace(os.Getenv("DB_PATH"))
		if path == "" {
			path = "/data/db/wekbgo.db"
		}
		if strings.HasPrefix(path, "file:") {
			u, err := url.Parse(path)
			if err != nil || u.Host != "" && u.Host != "localhost" {
				return nil, errors.New("DB_PATH must identify a local SQLite file")
			}
			path = u.Path
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, errors.New("invalid SQLite path")
		}
		if _, err := os.Stat(abs); err != nil {
			return nil, errors.New("SQLite database file does not exist")
		}
		dsn := (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(abs), "/")}).String() + "?mode=ro"
		db, err := sql.Open("sqlite3", dsn)
		if err != nil {
			return nil, errors.New("cannot open SQLite database read-only")
		}
		if err := db.PingContext(ctx); err != nil {
			db.Close()
			return nil, errors.New("cannot open SQLite database read-only")
		}
		return db, nil
	}
	if driver != "postgres" {
		return nil, fmt.Errorf("unsupported primary database driver: %s", driver)
	}
	dsn, _, err := database.PostgresDSNs(false)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL connection settings")
	}
	u, err := url.Parse(dsn)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL connection settings")
	}
	q := u.Query()
	q.Set("options", "-c default_transaction_read_only=on")
	u.RawQuery = q.Encode()
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		return nil, errors.New("cannot open PostgreSQL read-only session")
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, errors.New("cannot connect to PostgreSQL read-only session")
	}
	return db, nil
}
