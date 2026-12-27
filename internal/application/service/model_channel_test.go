package service

import (
	"context"
	"testing"

	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/models/api"
	runtime "github.com/somnifex/wekbgo/internal/models/runtime"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestChannelEmbeddingProbeOnlyAllowsUnknownDimensionDuringDiscovery(t *testing.T) {
	ch := &types.ModelChannel{Source: types.ModelSourceRemote, Provider: "generic", BaseURL: "https://example.com/v1"}
	m := &types.Model{Name: "unknown-embedding", Type: types.ModelTypeEmbedding}
	require.NoError(t, BindChannelForProbe(ch, m))
	require.ErrorContains(t, BindModelChannel(ch, m), "dimension is required")
	m.Parameters.EmbeddingParameters.Dimension = -1
	require.Error(t, BindChannelForProbe(ch, m))
	m.Parameters.EmbeddingParameters.Dimension = 1024
	require.NoError(t, BindModelChannel(ch, m))
}

func TestModelChannelLifecycle(t *testing.T) {
	t.Setenv("SYSTEM_AES_KEY", "0123456789abcdef0123456789abcdef")
	ctx := context.Background()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&types.ModelChannel{}, &types.Model{}))
	repo := repository.NewModelRepository(db)
	channels := repository.NewModelChannelRepository(db)
	svc := NewModelChannelService(channels, repo)
	models := NewModelService(nil, repo, channels, nil, nil)
	channel := &types.ModelChannel{Name: "Shared", Source: types.ModelSourceRemote, Provider: "openai", Secrets: types.ChannelSecrets{APIKey: "test-initial-secret", CustomHeaders: map[string]string{"X-Custom": "test-header-secret"}}}
	require.NoError(t, svc.Create(ctx, channel))
	chat := &types.Model{Name: "gpt-4o-mini", Type: types.ModelTypeKnowledgeQA}
	embedding := &types.Model{Name: "text-embedding-3-small", Type: types.ModelTypeEmbedding}
	embedding.Parameters.EmbeddingParameters.Dimension = 1536
	invalid := &types.Model{Name: "invalid", Type: "invalid"}
	duplicate := &types.Model{Name: chat.Name, Type: chat.Type}
	result, err := models.AddChannelModels(ctx, channel.ID, []*types.Model{chat, embedding, invalid, duplicate})
	require.NoError(t, err)
	require.Equal(t, []string{"", "", "channel does not support invalid", "duplicate model"}, result)
	require.NotEmpty(t, chat.ID)
	require.NotEmpty(t, embedding.ID)
	require.Error(t, svc.Delete(ctx, channel.ID))
	var stored string
	require.NoError(t, db.Raw("SELECT secrets FROM model_channels WHERE id = ?", channel.ID).Scan(&stored).Error)
	require.NotEmpty(t, stored)
	require.NotContains(t, stored, "test-initial-secret")
	require.NotContains(t, stored, "test-header-secret")
	require.NoError(t, db.Raw("SELECT parameters FROM models WHERE id = ?", chat.ID).Scan(&stored).Error)
	require.NotContains(t, stored, "test-initial-secret")
	require.NotContains(t, stored, "test-header-secret")
	_, err = svc.Change(ctx, channel.ID, func(c *types.ModelChannel) error { c.Secrets.APIKey = "test-rotated-secret"; return nil })
	require.NoError(t, err)
	for _, m := range []*types.Model{chat, embedding} {
		item, err := models.GetModelByID(ctx, m.ID)
		require.NoError(t, err)
		require.Equal(t, channel.ID, item.ChannelID)
		require.Equal(t, "test-rotated-secret", item.Parameters.APIKey)
		require.Equal(t, "test-header-secret", item.Parameters.CustomHeaders["X-Custom"])
	}
	_, err = svc.Change(ctx, channel.ID, func(c *types.ModelChannel) error { c.Status = "disabled"; return nil })
	require.NoError(t, err)
	_, err = models.GetModelByID(ctx, chat.ID)
	require.Error(t, err)
	_, err = models.GetModelForEdit(ctx, chat.ID)
	require.NoError(t, err)
	_, err = models.AddChannelModels(ctx, channel.ID, []*types.Model{{Name: "gpt-4o", Type: types.ModelTypeKnowledgeQA}})
	require.Error(t, err)
	second := &types.ModelChannel{Name: "Destination", Source: types.ModelSourceRemote, Provider: "openai"}
	require.NoError(t, svc.Create(ctx, second))
	chat.ChannelID = second.ID
	require.NoError(t, models.UpdateModel(ctx, chat))
	moved, err := models.GetModelByID(ctx, chat.ID)
	require.NoError(t, err)
	require.Equal(t, second.ID, moved.ChannelID)
	require.Empty(t, moved.Parameters.APIKey)
	require.Error(t, svc.Delete(ctx, channel.ID))
	require.NoError(t, repo.Delete(ctx, embedding.ID))
	require.NoError(t, svc.Delete(ctx, channel.ID))
}

func TestModelChannelGuardsAndEdgeCases(t *testing.T) {
	t.Setenv("SYSTEM_AES_KEY", "0123456789abcdef0123456789abcdef")
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	sqlDB.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&types.ModelChannel{}, &types.Model{}))

	repo := repository.NewModelRepository(db)
	channels := repository.NewModelChannelRepository(db)
	svc := NewModelChannelService(channels, repo)
	models := NewModelService(nil, repo, channels, nil, nil)
	adminCtx := context.WithValue(context.Background(), types.SystemAdminContextKey, true)
	userCtx := context.Background()

	// 1. 大小写不敏感重名校验 -> 409 Conflict
	first := &types.ModelChannel{Name: "Prod-OpenAI", Source: types.ModelSourceRemote, Provider: "openai"}
	require.NoError(t, svc.Create(adminCtx, first))
	dup := &types.ModelChannel{Name: "prod-openai", Source: types.ModelSourceRemote, Provider: "openai"}
	err = svc.Create(adminCtx, dup)
	require.Error(t, err)
	appErr, ok := errors.IsAppError(err)
	require.True(t, ok && appErr.HTTPCode == 409)

	// 2. 内置渠道非管理员修改 -> 403 Forbidden
	builtin := &types.ModelChannel{Name: "Builtin-Ch", Source: types.ModelSourceRemote, Provider: "openai", IsBuiltin: true}
	require.NoError(t, svc.Create(adminCtx, builtin))
	_, err = svc.Change(userCtx, builtin.ID, func(c *types.ModelChannel) error {
		c.Name = "Hijacked"
		return nil
	})
	require.Error(t, err)
	appErr, ok = errors.IsAppError(err)
	require.True(t, ok && appErr.HTTPCode == 403)
	_, err = svc.Change(adminCtx, builtin.ID, func(c *types.ModelChannel) error {
		c.Name = "Builtin-Updated"
		return nil
	})
	require.NoError(t, err)

	// 3. UpdateModel 跨渠道重名拦截
	second := &types.ModelChannel{Name: "Backup-OpenAI", Source: types.ModelSourceRemote, Provider: "openai"}
	require.NoError(t, svc.Create(adminCtx, second))
	m1 := &types.Model{Name: "gpt-4o", Type: types.ModelTypeKnowledgeQA, ChannelID: first.ID}
	m2 := &types.Model{Name: "gpt-4o", Type: types.ModelTypeKnowledgeQA, ChannelID: second.ID}
	require.NoError(t, models.CreateModel(adminCtx, m1))
	require.NoError(t, models.CreateModel(adminCtx, m2))
	m2.ChannelID = first.ID
	err = models.UpdateModel(adminCtx, m2)
	require.Error(t, err)

	// 4. LKEAP/Volcengine 禁止混配 Rerank 与其他类型模型
	lkeap := &types.ModelChannel{Name: "LKEAP-Chat", Source: types.ModelSourceRemote, Provider: "lkeap"}
	require.NoError(t, svc.Create(adminCtx, lkeap))
	chat := &types.Model{Name: "deepseek-v3", Type: types.ModelTypeKnowledgeQA}
	rerankModel := &types.Model{Name: "lke-reranker-base", Type: types.ModelTypeRerank}
	res, err := models.AddChannelModels(adminCtx, lkeap.ID, []*types.Model{chat, rerankModel})
	require.NoError(t, err)
	require.Equal(t, "", res[0])
	require.NotEmpty(t, res[1])
	_, err = svc.Change(adminCtx, lkeap.ID, func(c *types.ModelChannel) error {
		c.Secrets.AppSecret = "test-signing-secret"
		return nil
	})
	require.ErrorContains(t, err, "signed rerank channels")
	unchanged, err := channels.Get(adminCtx, lkeap.ID)
	require.NoError(t, err)
	require.Empty(t, unchanged.Secrets.AppSecret)

	// 5. ListModels 跳过渠道被硬删的孤立记录，不拖垮全局列表
	orphan := &types.Model{ID: "orphan-model", Name: "orphan", Type: types.ModelTypeKnowledgeQA, Source: types.ModelSourceRemote, ChannelID: "missing-channel", Status: types.ModelStatusActive}
	require.NoError(t, db.Create(orphan).Error)
	list, err := models.ListModels(adminCtx)
	require.NoError(t, err)
	for _, item := range list {
		require.NotEqual(t, "orphan-model", item.ID)
	}

	// 6. Create 与 Test 双重 SSRF 拦截
	ssrfCh := &types.ModelChannel{Name: "Loopback", Source: types.ModelSourceRemote, Provider: "openai", BaseURL: "http://127.0.0.1:8080/v1"}
	require.Error(t, svc.Create(adminCtx, ssrfCh))
	seededSSRF := &types.ModelChannel{ID: "ssrf-seeded", Name: "SeededLoopback", Source: types.ModelSourceRemote, Provider: "openai", BaseURL: "http://127.0.0.1:8080/v1", Status: "active"}
	require.NoError(t, db.Create(seededSSRF).Error)
	err = svc.Test(adminCtx, seededSSRF.ID)
	require.Error(t, err)
}

func TestChannelTestProtocolBuilders(t *testing.T) {
	anthropicDef, ok := runtime.Get("anthropic")
	require.True(t, ok)
	u, proto := buildChannelTestRequest(&types.ModelChannel{Provider: "anthropic"}, anthropicDef.Definition, "https://api.anthropic.com/v1")
	require.Equal(t, "https://api.anthropic.com/v1/models", u)
	require.Equal(t, api.APIAnthropicMessages, proto)

	azureDef, ok := runtime.Get("azure_openai")
	require.True(t, ok)
	u, _ = buildChannelTestRequest(&types.ModelChannel{
		Provider: "azure_openai", ExtraConfig: map[string]string{"api_version": "2024-10-21"},
	}, azureDef.Definition, "https://demo.openai.azure.com")
	require.Contains(t, u, "api-version=2024-10-21")

	lkeapDef, ok := runtime.Get("lkeap")
	require.True(t, ok)
	require.True(t, isSignedRerankChannel(&types.ModelChannel{Provider: "lkeap", Secrets: types.ChannelSecrets{AppSecret: "sec"}}, lkeapDef.Definition))
	require.False(t, isSignedRerankChannel(&types.ModelChannel{Provider: "lkeap", BaseURL: "https://api.lkeap.cloud.tencent.com/v1"}, lkeapDef.Definition))
}
