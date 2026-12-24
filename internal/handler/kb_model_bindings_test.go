package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/application/service"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type initBindingModels struct{ interfaces.ModelService }

func (initBindingModels) GetModelByID(_ context.Context, id string) (*types.Model, error) {
	switch id {
	case "chat":
		return &types.Model{Type: types.ModelTypeKnowledgeQA, Status: types.ModelStatusActive}, nil
	case "vector":
		return &types.Model{Type: types.ModelTypeEmbedding, Status: types.ModelStatusActive}, nil
	case "vision":
		return &types.Model{Type: types.ModelTypeKnowledgeQA, Status: types.ModelStatusActive, Parameters: types.ModelParameters{SupportsVision: true}}, nil
	case "speech":
		return &types.Model{Type: types.ModelTypeASR, Status: types.ModelStatusActive}, nil
	default:
		return nil, service.ErrModelNotFound
	}
}

type initBindingRepo struct {
	interfaces.KnowledgeBaseRepository
	saved *types.KnowledgeBase
}

func (r *initBindingRepo) UpdateKnowledgeBase(_ context.Context, kb *types.KnowledgeBase) error {
	r.saved = kb
	return nil
}

func TestUpdateKBConfigModelBindings(t *testing.T) {
	for _, tc := range []struct {
		name, fields string
		code         int
	}{
		{"问答类型错误", `"llmModelId":"vector"`, 400},
		{"向量类型错误", `"llmModelId":"chat","embeddingModelId":"chat"`, 400},
		{"启用但缺语音模型", `"llmModelId":"chat","asr_config":{"enabled":true}`, 400},
		{"语音类型错误", `"llmModelId":"chat","asr_config":{"enabled":true,"model_id":"vector"}`, 400},
		{"语音引用不存在", `"llmModelId":"chat","asr_config":{"enabled":true,"model_id":"unknown"}`, 400},
		{"视觉开关缺模型", `"llmModelId":"chat","multimodal":{"enabled":true}`, 400},
		{"问答不支持视觉", `"llmModelId":"chat","vlm_config":{"enabled":true,"model_id":"chat"}`, 400},
		{"视觉引用不存在", `"llmModelId":"chat","vlm_config":{"enabled":true,"model_id":"unknown"}`, 400},
		{"有效绑定", `"llmModelId":"chat","embeddingModelId":"vector","asr_config":{"enabled":true,"model_id":" speech "},"vlm_config":{"enabled":true,"model_id":"vision"}`, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &initBindingRepo{}
			h := InitializationHandler{modelService: initBindingModels{}, kbService: &searchKBStub{}, kbRepository: r}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Params = gin.Params{{Key: "kbId", Value: "kb"}}
			ctx := types.WithCaller(t.Context(), types.Caller{TenantID: 1, UserID: "user"})
			c.Request = httptest.NewRequestWithContext(ctx, "PUT", "/initialization/config/kb", strings.NewReader(`{"documentSplitting":{"chunkSize":970},`+tc.fields+"}"))
			h.UpdateKBConfig(c)
			if tc.code == 400 {
				require.Nil(t, r.saved)
				require.NotEmpty(t, c.Errors)
				app, ok := apperrors.IsAppError(c.Errors.Last().Err)
				require.True(t, ok)
				require.Equal(t, tc.code, app.HTTPCode)
				return
			}
			require.Empty(t, c.Errors)
			require.Equal(t, 200, w.Code)
			require.NotNil(t, r.saved)
			require.Equal(t, 970, r.saved.ChunkingConfig.ChunkSize)
			require.Equal(t, "speech", r.saved.ASRConfig.ModelID)
			require.Equal(t, "vision", r.saved.VLMConfig.ModelID)
		})
	}
}

func TestKBSaveError(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
	}{
		{repository.ErrKnowledgeBaseNotFound, 404},
		{fmt.Errorf("update: %w", repository.ErrKnowledgeBaseNotFound), 404},
		{apperrors.NewBadRequestError("invalid binding"), 400},
		{errors.New("database unavailable"), 500},
	} {
		app, ok := apperrors.IsAppError(kbSaveError(t.Context(), tc.err))
		require.True(t, ok)
		require.Equal(t, tc.code, app.HTTPCode)
	}
}
