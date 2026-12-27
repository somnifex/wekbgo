package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/application/service"
	"github.com/somnifex/wekbgo/internal/middleware"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestChannelRequestCredentialUpdates(t *testing.T) {
	channel := &types.ModelChannel{
		Provider: "lkeap", Source: types.ModelSourceRemote, BaseURL: "https://example.com",
		Secrets: types.ChannelSecrets{
			APIKey: "key", AppSecret: "secret", CustomHeaders: map[string]string{"X-Test": "first"},
		},
		ExtraConfig: map[string]string{"region": "ap-guangzhou"},
	}
	require.NoError(t, (channelRequest{Name: "renamed"}).apply(channel))
	require.Equal(t, "key", channel.Secrets.APIKey)
	require.Equal(t, "secret", channel.Secrets.AppSecret)
	require.Equal(t, "first", channel.Secrets.CustomHeaders["X-Test"])
	empty := ""
	require.NoError(t, (channelRequest{AppSecret: &empty, CustomHeaders: map[string]string{}}).apply(channel))
	require.Equal(t, "key", channel.Secrets.APIKey)
	require.Empty(t, channel.Secrets.AppSecret)
	require.Empty(t, channel.Secrets.CustomHeaders)
	require.NoError(t, (channelRequest{Provider: "openai"}).apply(channel))
	require.Empty(t, channel.Secrets.APIKey)
	require.Empty(t, channel.BaseURL)
	require.Empty(t, channel.ExtraConfig)
}

func TestChannelHTTPWorkflow(t *testing.T) {
	t.Setenv("SYSTEM_AES_KEY", "0123456789abcdef0123456789abcdef")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&types.ModelChannel{}, &types.Model{}))
	repo := repository.NewModelChannelRepository(db)
	models := service.NewModelService(nil, repository.NewModelRepository(db), repo, nil, nil)
	h := NewModelChannelHandler(service.NewModelChannelService(repo, repository.NewModelRepository(db)), models)
	r := gin.New()
	r.Use(middleware.ErrorHandler())
	r.POST("/model-channels", h.Create)
	r.GET("/model-channels", h.List)
	r.POST("/model-channels/:id/models", h.Batch)
	r.GET("/model-channels/:id/models", h.Models)
	r.PUT("/model-channels/:id", h.Update)
	r.PUT("/model-channels/:id/credentials", h.Credentials)
	r.DELETE("/model-channels/:id/credentials/:field", h.ClearCredential)
	r.DELETE("/model-channels/:id", h.Delete)
	modelHandler := NewModelHandler(models)
	r.PUT("/models/:id", modelHandler.UpdateModel)
	ctx := context.WithValue(context.Background(), types.SystemAdminContextKey, true)
	request := func(method, path, body string, status int) json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, w.Body.String())
		for _, secret := range []string{"channel-key-before", "channel-key-after", "channel-header-value"} {
			require.NotContains(t, w.Body.String(), secret)
		}
		var response struct {
			Data    json.RawMessage
			Success bool
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		require.Equal(t, status == 200, response.Success)
		return response.Data
	}
	var channel channelResponse
	require.NoError(t, json.Unmarshal(request("POST", "/model-channels", `{"name":"Shared","provider":"openai","api_key":"channel-key-before","custom_headers":{"X-Test":"channel-header-value"}}`, 200), &channel))
	require.NotEmpty(t, channel.ID)
	require.True(t, channel.Credentials["api_key"].Configured)
	path := "/model-channels/" + channel.ID
	var results []batchResult
	batch := `{"models":[{"name":"gpt-4o-mini","type":"KnowledgeQA"},{"name":"text-embedding-3-small","type":"Embedding","parameters":{"embedding_parameters":{"dimension":1536}}},{"name":"gpt-4o-mini","type":"KnowledgeQA"}]}`
	require.NoError(t, json.Unmarshal(request("POST", path+"/models", batch, 200), &results))
	require.Len(t, results, 3)
	require.Equal(t, 2, results[2].Index)
	require.Equal(t, "duplicate model", results[2].Error)
	var channels []channelResponse
	require.NoError(t, json.Unmarshal(request("GET", "/model-channels", "", 200), &channels))
	require.Len(t, channels, 1)
	require.EqualValues(t, 2, channels[0].ModelCount)
	request("GET", path+"/models", "", 200)
	request("DELETE", path, "", 409)
	request("PUT", path+"/credentials", `{"api_key":"channel-key-after"}`, 200)
	for _, result := range results[:2] {
		require.NotNil(t, result.Model)
		entry, err := models.GetModelByID(ctx, result.Model.ID)
		require.NoError(t, err)
		require.Equal(t, channel.ID, entry.ChannelID)
		require.Equal(t, "channel-key-after", entry.Parameters.APIKey)
		require.Equal(t, "channel-header-value", entry.Parameters.CustomHeaders["X-Test"])
	}
	embPath := "/models/" + results[1].Model.ID
	request("PUT", embPath, `{"parameters":{"embedding_parameters":{"truncate_prompt_tokens":512}}}`, 200)
	request("PUT", embPath, `{"parameters":{"embedding_parameters":{"dimension":1536}}}`, 200)
	emb, err := models.GetModelForEdit(ctx, results[1].Model.ID)
	require.NoError(t, err)
	require.EqualValues(t, 512, emb.Parameters.EmbeddingParameters.TruncatePromptTokens)
	first := results[0].Model
	entry, err := models.GetModelForEdit(ctx, first.ID)
	require.NoError(t, err)
	entry.Parameters.SupportsVision = true
	entry.Parameters.ContextWindow = 1234
	entry.Parameters.MaxOutputTokens = 321
	entry.Parameters.MaxConcurrency = 4
	require.NoError(t, repository.NewModelRepository(db).Update(ctx, entry))
	request("PUT", "/models/"+first.ID, "{\"display_name\":\"Renamed\",\"parameters\":{\"extra_config\":{}}}", 200)
	updated, err := models.GetModelForEdit(ctx, first.ID)
	require.NoError(t, err)
	require.Equal(t, "Renamed", updated.DisplayName)
	require.True(t, updated.Parameters.SupportsVision)
	require.Equal(t, 1234, updated.Parameters.ContextWindow)
	require.Equal(t, 321, updated.Parameters.MaxOutputTokens)
	require.Equal(t, 4, updated.Parameters.MaxConcurrency)
	request("PUT", path, `{"status":"disabled"}`, 200)
	request("POST", path+"/models", batch, 409)
	for _, result := range results[:2] {
		_, err := models.GetModelByID(ctx, result.Model.ID)
		require.Error(t, err)
	}

	// custom_headers 轮换与清除 + provider 过滤 + 重名 409
	request("PUT", path, `{"status":"active"}`, 200)
	request("PUT", path+"/credentials", `{"custom_headers":{"X-Rotated":"new-val"}}`, 200)
	entryAfterRotate, err := models.GetModelByID(ctx, results[0].Model.ID)
	require.NoError(t, err)
	require.Equal(t, "new-val", entryAfterRotate.Parameters.CustomHeaders["X-Rotated"])
	require.NotContains(t, entryAfterRotate.Parameters.CustomHeaders, "X-Test")

	request("DELETE", path+"/credentials/custom_headers", "", 200)
	entryAfterClear, err := models.GetModelByID(ctx, results[0].Model.ID)
	require.NoError(t, err)
	require.Empty(t, entryAfterClear.Parameters.CustomHeaders)

	var filtered []channelResponse
	require.NoError(t, json.Unmarshal(request("GET", "/model-channels?provider=openai", "", 200), &filtered))
	require.Len(t, filtered, 1)
	require.NoError(t, json.Unmarshal(request("GET", "/model-channels?provider=anthropic", "", 200), &filtered))
	require.Empty(t, filtered)

	request("POST", "/model-channels", `{"name":"shared","provider":"openai"}`, 409)
}

func TestLoadTestModelAppliesDraftOverrides(t *testing.T) {
	t.Setenv("SYSTEM_AES_KEY", "0123456789abcdef0123456789abcdef")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&types.ModelChannel{}, &types.Model{}))

	chRepo := repository.NewModelChannelRepository(db)
	mRepo := repository.NewModelRepository(db)
	chSvc := service.NewModelChannelService(chRepo, mRepo)
	mSvc := service.NewModelService(nil, mRepo, chRepo, nil, nil)
	ctx := context.WithValue(context.Background(), types.SystemAdminContextKey, true)

	ch := &types.ModelChannel{Name: "OpenAI", Source: types.ModelSourceRemote, Provider: "openai", Secrets: types.ChannelSecrets{APIKey: "sk-live"}}
	require.NoError(t, chSvc.Create(ctx, ch))
	m := &types.Model{Name: "text-embedding-3-small", Type: types.ModelTypeEmbedding, ChannelID: ch.ID}
	m.Parameters.EmbeddingParameters.Dimension = 1536
	require.NoError(t, mSvc.CreateModel(ctx, m))

	initHandler := &InitializationHandler{modelService: mSvc, channels: chRepo}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/test", nil).WithContext(ctx)

	override := initHandler.loadTestModel(c, ModelTestRequest{
		ModelID:                   m.ID,
		ModelName:                 "text-embedding-3-large",
		Dimension:                 1024,
		SupportsDimensionOverride: true,
		ExtraConfig:               map[string]string{"remote_model_name": "custom-remote"},
	}, types.ModelTypeEmbedding)
	require.NotNil(t, override)
	require.Equal(t, "text-embedding-3-large", override.Name)
	require.Equal(t, 1024, override.Parameters.EmbeddingParameters.Dimension)
	require.True(t, override.Parameters.EmbeddingParameters.SupportsDimensionOverride)
	require.Equal(t, "custom-remote", override.Parameters.ExtraConfig["remote_model_name"])
	require.Equal(t, "sk-live", override.Parameters.APIKey)
}
