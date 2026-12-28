package service

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/database"
	modelruntime "github.com/somnifex/wekbgo/internal/models/runtime"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func catalogDB(t *testing.T, initial types.ModelCatalogConfig) *ModelCatalogService {
	t.Helper()
	t.Chdir("../../..")
	t.Setenv("MODELS_CONFIG", t.TempDir()+"/models.json")
	before := modelruntime.SnapshotCurrent()
	t.Cleanup(func() { modelruntime.RestoreSnapshot(before) })
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	require.NoError(t, db.AutoMigrate(&types.ModelCatalogConfig{}))
	require.NoError(t, db.Create(&initial).Error)
	return NewModelCatalogService(repository.NewModelCatalogRepository(db), nil)
}

func catalogSize(state *CatalogState) int {
	total := 0
	for _, v := range state.Effective {
		total += len(v.Models)
	}
	return total
}

func TestCatalogPublication(t *testing.T) {
	ctx := context.Background()
	empty := types.JSON(`{"providers":{}}`)
	s := catalogDB(t, types.ModelCatalogConfig{ID: 1, Overlay: empty, History: types.JSON("[]")})
	state, err := s.State(ctx)
	require.NoError(t, err)
	require.Zero(t, catalogSize(state))
	template, err := os.ReadFile("config/templates/models.json")
	require.NoError(t, err)
	req := CatalogUpdate{Baseline: state.Baseline, Overlay: template}
	preview, err := s.Preview(ctx, req)
	require.NoError(t, err)
	require.Equal(t, 74, catalogSize(preview))
	state, err = s.State(ctx)
	require.NoError(t, err)
	require.Zero(t, catalogSize(state))
	state, err = s.Publish(ctx, req)
	require.NoError(t, err)
	require.Equal(t, 74, catalogSize(state))
	_, err = s.Publish(ctx, req)
	require.ErrorIs(t, err, repository.ErrCatalogVersionConflict)
	replica := NewModelCatalogService(s.repo, nil)
	state, err = replica.State(ctx)
	require.NoError(t, err)
	require.Equal(t, 74, catalogSize(state))
	req.Version = state.Version
	req.Overlay = json.RawMessage(empty)
	state, err = s.Publish(ctx, req)
	require.NoError(t, err)
	require.Zero(t, catalogSize(state))
	require.NoError(t, replica.Sync(ctx))
	require.Equal(t, state.Version, replica.applied)
	req.Version = state.Version
	req.Overlay = state.History[0].Overlay
	state, err = s.Publish(ctx, req)
	require.NoError(t, err)
	require.Equal(t, 74, catalogSize(state))
	for _, bad := range []string{`{"models":[{"id":"dup"},{"id":"DUP"}]}`, `{"models":[{"id":""}]}`, `{"api_key":"x"}`, `{"models":[],"models":[]}`, `{"model_overrides":{}}`} {
		req.Version = state.Version
		req.Overlay = json.RawMessage(`{"providers":{"openai":` + bad + `}}`)
		_, err = s.Publish(ctx, req)
		require.ErrorIs(t, err, ErrInvalidCatalog)
	}
	state, err = s.State(ctx)
	require.NoError(t, err)
	require.Equal(t, 74, catalogSize(state))
}

func TestCatalogPreviewOmitsDeploymentConnection(t *testing.T) {
	initial := catalogDB(t, types.ModelCatalogConfig{ID: 1, Overlay: types.JSON(`{"providers":{}}`), History: types.JSON("[]")})
	deployment := `{"providers":{"openai":{"base_url":"https://private.example.org/v1","api_key":"fixture-key","headers":{"X-Private":"fixture-header"}}}}`
	require.NoError(t, os.WriteFile(os.Getenv("MODELS_CONFIG"), []byte(deployment), 0600))
	s := NewModelCatalogService(initial.repo, nil)
	require.Empty(t, s.deploymentError)
	require.NotEqual(t, initial.baseline, s.baseline)
	req := CatalogUpdate{Baseline: s.baseline, Overlay: json.RawMessage(`{"providers":{"openai":{"models":[{"id":"preview-model"}]}}}`)}
	preview, err := s.Preview(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, 1, catalogSize(preview))
	raw, err := json.Marshal(preview)
	require.NoError(t, err)
	for _, field := range []string{`"base_url":`, `"api_key":`, `"headers":`, "private.example.org", "fixture-key", "X-Private", "fixture-header"} {
		require.NotContains(t, string(raw), field)
	}
	req.Overlay = json.RawMessage(deployment)
	_, err = s.Preview(t.Context(), req)
	require.ErrorIs(t, err, ErrInvalidCatalog)
}

func TestUpgradeCatalogPreservesOnlySelectedModels(t *testing.T) {
	ctx := context.Background()
	template, err := os.ReadFile("../../../config/templates/models.json")
	require.NoError(t, err)
	history := types.JSON(`[{"version":1,"overlay":{"providers":{"aliyun":{"model_overrides":{"qwen3.8-max":{"reasoning":false}}}}}}]`)
	s := catalogDB(t, types.ModelCatalogConfig{ID: 1, Version: 2, Overlay: template, History: history})
	state, err := s.State(ctx)
	require.NoError(t, err)
	require.Empty(t, state.SyncError)
	require.Equal(t, 74, catalogSize(state))
	require.Equal(t, uint64(2), state.Version)
	require.Contains(t, string(state.Overlay), "thinking_always_send")
	require.NotContains(t, string(state.History[0].Overlay), "model_overrides")
	restored, err := s.Publish(ctx, CatalogUpdate{Version: 2, Baseline: state.Baseline, Overlay: state.History[0].Overlay})
	require.NoError(t, err)
	require.Equal(t, 1, catalogSize(restored))
	r, err := s.target.Resolve(modelruntime.Ref{Provider: "aliyun", Model: "qwen3.8-max"})
	require.NoError(t, err)
	require.False(t, r.Spec.Reasoning)
	require.NotEmpty(t, r.Spec.Compat)
	require.NotZero(t, r.Spec.ContextWindow)
}

// PostgreSQL stores JSONB with its own key ordering and whitespace. Verify the
// legacy row and history are converted once and a new import stays standalone.
func TestPostgresCatalogUpgrade(t *testing.T) {
	dsn := os.Getenv("WEKBGO_SCHEMA_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL database")
	}
	t.Chdir("../../..")
	t.Setenv("MODELS_CONFIG", t.TempDir()+"/models.json")
	before := modelruntime.SnapshotCurrent()
	t.Cleanup(func() { modelruntime.RestoreSnapshot(before) })
	require.NoError(t, database.PrepareSchema(dsn, true))
	db, err := gorm.Open(postgres.Open(dsn))
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	defer conn.Close()
	checkLegacyChannel(t, db)
	tx := db.Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	require.NoError(t, tx.Exec(`CREATE TEMP TABLE model_catalog_configs (LIKE public.model_catalog_configs INCLUDING ALL) ON COMMIT DROP`).Error)
	require.NoError(t, tx.Exec(`INSERT INTO model_catalog_configs(id,version,standalone,overlay,history) VALUES(1,3,false,'{"providers":{"aliyun":{"models":[{"id":"qwen3.8-max","name":"custom"}]}}}','[]')`).Error)
	repo := repository.NewModelCatalogRepository(tx)
	ctx := context.Background()
	s := NewModelCatalogService(repo, nil)
	state, err := s.State(ctx)
	require.NoError(t, err)
	require.Empty(t, state.SyncError)
	require.Equal(t, 1, catalogSize(state))
	require.Contains(t, string(state.Overlay), "thinking_always_send")
	require.Contains(t, string(state.Overlay), "custom")
	template, err := os.ReadFile("config/templates/models.json")
	require.NoError(t, err)
	_, err = s.Publish(ctx, CatalogUpdate{Version: 3, Baseline: state.Baseline, Overlay: template})
	require.NoError(t, err)
	state, err = NewModelCatalogService(repo, nil).State(ctx)
	require.NoError(t, err)
	require.Empty(t, state.SyncError)
	require.Equal(t, 74, catalogSize(state))
	require.JSONEq(t, string(template), string(state.Overlay))
	require.Len(t, state.History, 1)
	require.Contains(t, string(state.History[0].Overlay), "thinking_always_send")
}

func TestSQLiteLegacyChannel(t *testing.T) {
	db := recoverySQLite(t)
	t.Chdir("../../..")
	t.Setenv("MODELS_CONFIG", t.TempDir()+"/models.json")
	checkLegacyChannel(t, db)
}

func checkLegacyChannel(t *testing.T, db *gorm.DB) {
	t.Helper()
	t.Setenv("SYSTEM_AES_KEY", "0123456789abcdef0123456789abcdef")
	before := modelruntime.SnapshotCurrent()
	defer modelruntime.RestoreSnapshot(before)
	tx := db.Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	ctx := t.Context()
	repo, channels := repository.NewModelRepository(tx), repository.NewModelChannelRepository(tx)
	channel := &types.ModelChannel{Name: "legacy", Source: types.ModelSourceRemote, Provider: "openai", Secrets: types.ChannelSecrets{APIKey: "legacy-fixture"}}
	require.NoError(t, NewModelChannelService(channels, repo).Create(ctx, channel))
	chat := &types.Model{Name: "legacy-chat", Type: types.ModelTypeKnowledgeQA}
	result, err := NewModelService(nil, repo, channels, nil, nil).AddChannelModels(ctx, channel.ID, []*types.Model{chat})
	require.NoError(t, err)
	require.Equal(t, []string{""}, result)
	require.NoError(t, tx.Exec(`UPDATE model_catalog_configs SET version=3,standalone=false,overlay='{"providers":{}}',history='[]' WHERE id=1`).Error)
	state, err := NewModelCatalogService(repository.NewModelCatalogRepository(tx), nil).State(ctx)
	require.NoError(t, err)
	require.Empty(t, state.SyncError)
	require.EqualValues(t, 3, state.Version)
	require.Zero(t, catalogSize(state))
	loaded, err := NewModelService(nil, repo, channels, nil, nil).GetModelByID(ctx, chat.ID)
	require.NoError(t, err)
	require.Equal(t, channel.ID, loaded.ChannelID)
	require.Equal(t, channel.Secrets.APIKey, loaded.Parameters.APIKey)
	require.Equal(t, chat.Name, loaded.Name)
}
