package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/application/service"
	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/datasource"
	"github.com/somnifex/wekbgo/internal/middleware"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type credentialProbe struct {
	datasource.Connector
	kind string
}

func (p credentialProbe) Type() string                                          { return p.kind }
func (credentialProbe) Validate(context.Context, *types.DataSourceConfig) error { return nil }

func TestDataSourceCredentialEdits(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "sources.db"), false, true, &gorm.Config{})
		require.NoError(t, err)
		defer closeDB()
		checkCredentialEdits(t, db)
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("WEKBGO_DOCUMENT_TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("requires initialized disposable PostgreSQL")
		}
		db, err := gorm.Open(postgres.Open(dsn))
		require.NoError(t, err)
		pool, err := db.DB()
		require.NoError(t, err)
		defer pool.Close()
		checkCredentialEdits(t, db)
	})
}

func checkCredentialEdits(t *testing.T, db *gorm.DB) {
	t.Helper()
	tx := db.Begin()
	defer tx.Rollback()
	repo := repository.NewDataSourceRepository(tx)
	registry := datasource.NewConnectorRegistry()
	for _, kind := range []string{types.ConnectorTypeDingTalk, types.ConnectorTypeWeComDrive} {
		require.NoError(t, registry.Register(credentialProbe{kind: kind}))
	}
	kb := &searchKBStub{}
	svc := service.NewDataSourceService(repo, nil, nil, kb, nil, registry, nil, nil, nil, nil)
	sources := NewDataSourceHandler(svc, kb)
	credentials := NewDataSourceCredentialsHandler(svc, kb)
	router := gin.New()
	router.Use(middleware.ErrorHandler())
	router.POST("/datasource", sources.CreateDataSource)
	router.PUT("/datasource/:id", sources.UpdateDataSource)
	router.GET("/datasource/:id/resources", sources.ListAvailableResources)
	router.PUT("/datasource/:id/credentials", credentials.Put)
	router.DELETE("/datasource/:id/credentials/:field", credentials.DeleteField)
	ctx := knowledgeRequest(t, "one")
	request := func(ctx context.Context, method, path string, body any, status int) {
		t.Helper()
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		w := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, method, "/datasource"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, w.Body.String())
		require.NotContains(t, w.Body.String(), "fixture-private")
	}
	read := func(id string) *types.DataSource {
		t.Helper()
		row, err := repo.FindByID(ctx, id)
		require.NoError(t, err)
		return row
	}
	original := &types.Knowledge{ID: "original", KnowledgeBaseID: "one", Type: types.KnowledgeTypeManual, Channel: types.ChannelWecom}
	require.NoError(t, tx.Create(original).Error)
	draft := gin.H{"id": "drive", "name": "微盘", "knowledge_base_id": "one", "type": "wecom_drive", "status": "paused", "config": gin.H{}}
	request(ctx, "POST", "", draft, 201)
	foreign := types.WithAPIKeyScope(ctx, types.APIKeyScope{KeyID: 9, KnowledgeBaseIDs: types.StringArray{"other"}})
	request(foreign, "GET", "/drive/resources?page_size=5", nil, 403)
	request(knowledgeRequest(t, "other"), "GET", "/drive/resources", nil, 404)
	drive := read("drive")
	key := strings.Repeat("a", 32)
	t.Setenv("SYSTEM_AES_KEY", key)
	nested := func(secret string) map[string]any {
		return map[string]any{"nested": []any{map[string]any{"token": secret}, true, 4.0}}
	}
	initial := nested("enc:v1:fixture-private-first")
	draft["id"], draft["name"], draft["type"] = "ding", "钉钉", "dingtalk"
	draft["config"] = gin.H{"credentials": initial}
	request(ctx, "POST", "", draft, 201)
	check := func(want map[string]any) {
		t.Helper()
		row := read("ding")
		cfg, err := row.ConnectorConfig()
		require.NoError(t, err)
		require.Equal(t, want, cfg.Credentials)
	}
	check(initial)
	saved := read("ding")
	require.NotContains(t, string(saved.Config), "fixture-private")
	for _, step := range []struct{ name, key string }{
		{"无密钥", ""}, {"轮换后", strings.Repeat("b", 32)},
	} {
		name, other := step.name, step.key
		t.Setenv("SYSTEM_AES_KEY", other)

		request(ctx, "PUT", "/ding", gin.H{"name": name, "updated_at": read("ding").UpdatedAt}, 200)
		current := read("ding")
		require.Equal(t, name, current.Name)
		require.Equal(t, saved.Config, current.Config)
		if other == "" {
			request(ctx, "PUT", "/ding/credentials", gin.H{"credentials": initial}, 400)
		}
	}
	t.Setenv("SYSTEM_AES_KEY", key)
	check(initial)
	stale := read("ding").UpdatedAt
	next := nested("fixture-private-second")
	request(ctx, "PUT", "/ding/credentials", gin.H{"credentials": next, "updated_at": stale}, 200)
	request(ctx, "PUT", "/ding", gin.H{"updated_at": stale, "name": "过期", "config": draft["config"]}, 409)
	request(ctx, "PUT", "/ding", gin.H{"name": "旧客户端", "config": draft["config"]}, 200)
	check(next)
	request(ctx, "DELETE", "/ding/credentials/credentials", nil, 204)
	check(nil)
	t.Setenv("SYSTEM_AES_KEY", "")
	request(ctx, "PUT", "/ding/credentials", gin.H{"credentials": next}, 200)
	t.Setenv("SYSTEM_AES_KEY", key)
	check(next)
	require.Equal(t, drive.Config, read("drive").Config)
	persisted, err := repository.NewKnowledgeRepository(tx).GetKnowledgeByID(ctx, original.ID)
	require.NoError(t, err)
	require.Equal(t, "wecom", persisted.Channel)
}
