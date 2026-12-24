package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

type settingsRepo struct {
	interfaces.KnowledgeBaseRepository
	row    types.KnowledgeBase
	writes int
}

func (r *settingsRepo) GetKnowledgeBaseByID(context.Context, string) (*types.KnowledgeBase, error) {
	kb := r.row
	return &kb, nil
}
func (r *settingsRepo) UpdateKnowledgeBase(_ context.Context, kb *types.KnowledgeBase) error {
	r.writes++
	r.row = *kb
	return nil
}

type settingsModels struct{ interfaces.ModelService }

func (settingsModels) GetModelByID(_ context.Context, id string) (*types.Model, error) {
	m := &types.Model{Status: types.ModelStatusActive}
	switch id {
	case "vision":
		m.Type = types.ModelTypeVLLM
	case "ok", "multimodal":
		m.Type = types.ModelTypeKnowledgeQA
		m.Parameters.SupportsVision = id == "multimodal"
	case "asr":
		m.Type = types.ModelTypeASR
	case "embedding":
		m.Type = types.ModelTypeEmbedding
	case "downloading":
		return nil, errModelInactive
	case "offline":
		return nil, context.DeadlineExceeded
	default:
		return nil, ErrModelNotFound
	}
	return m, nil
}

func TestKBModelBindings(t *testing.T) {
	for _, id := range []string{"", "invalid", "ok", "downloading", "offline"} {
		v := types.VLMConfig{Enabled: true, ModelID: id}
		err := KBModelBindings{Vision: &v}.Validate(t.Context(), settingsModels{})
		app, ok := apperrors.IsAppError(err)
		require.True(t, ok, id)
		if id == "offline" {
			require.Equal(t, 500, app.HTTPCode)
		} else {
			require.Equal(t, 400, app.HTTPCode)
		}
	}
	for _, id := range []string{"vision", "multimodal"} {
		v := types.VLMConfig{Enabled: true, ModelID: " " + id + " ", DescriptionLanguage: " zh "}
		a := types.ASRConfig{Enabled: true, ModelID: " asr "}
		bindings := KBModelBindings{Vision: &v, Speech: &a}
		require.NoError(t, bindings.Validate(t.Context(), settingsModels{}))
		require.Equal(t, id, v.ModelID)
		require.Equal(t, "zh", v.DescriptionLanguage)
		require.Equal(t, "asr", a.ModelID)
		v.Enabled = false
		a.Enabled = false
		require.NoError(t, bindings.Validate(t.Context(), nil))
		require.Empty(t, v.ModelID)
		require.Empty(t, a.ModelID)
	}
}

func TestCreateRejectsInvalidBindingsBeforePersistence(t *testing.T) {
	s := knowledgeBaseService{modelService: settingsModels{}}
	ctx := types.WithExecutionTenant(t.Context(), 7)
	for _, kb := range []types.KnowledgeBase{
		{SummaryModelID: "embedding"}, {EmbeddingModelID: "ok"},
		{ASRConfig: types.ASRConfig{Enabled: true, ModelID: "embedding"}},
		{VLMConfig: types.VLMConfig{Enabled: true, ModelID: "embedding"}},
		{VLMConfig: types.VLMConfig{Enabled: true}}, {ASRConfig: types.ASRConfig{Enabled: true}},
	} {
		_, err := s.CreateKnowledgeBase(ctx, &kb)
		app, ok := apperrors.IsAppError(err)
		require.True(t, ok)
		require.Equal(t, 400, app.HTTPCode)
	}
}

func TestEditorChecksUnchangedBindingAndClearsDisabledASR(t *testing.T) {
	r := &settingsRepo{row: types.KnowledgeBase{ID: "kb", EmbeddingModelID: "invalid", ASRConfig: types.ASRConfig{Enabled: true, ModelID: "asr"}}}
	s := knowledgeBaseService{repo: r, modelService: settingsModels{}}
	id := "invalid"
	_, err := s.UpdateKnowledgeBase(t.Context(), "kb", "new", "", &types.KnowledgeBaseConfig{EmbeddingModelID: &id}, nil)
	require.Error(t, err)
	require.Zero(t, r.writes)
	_, err = s.UpdateKnowledgeBase(t.Context(), "kb", "new", "", &types.KnowledgeBaseConfig{ASRConfig: &types.ASRConfig{ModelID: "asr"}}, nil)
	require.NoError(t, err)
	require.Equal(t, 1, r.writes)
	require.Empty(t, r.row.ASRConfig.ModelID)
	require.Equal(t, id, r.row.EmbeddingModelID)
}

func TestEditorValidatesBeforeSingleWrite(t *testing.T) {
	r := &settingsRepo{row: types.KnowledgeBase{ID: "kb", Name: "原名", ChunkingConfig: types.ChunkingConfig{ChunkSize: 768, ChunkOverlap: 68, ParserEngineRules: []types.ParserEngineRule{{Engine: "simple"}}, TableMetadataInstructions: "保留"}}}
	s := knowledgeBaseService{repo: r, modelService: settingsModels{}}
	id := "invalid"
	cfg := &types.KnowledgeBaseConfig{SummaryModelID: &id, WikiConfig: &types.WikiConfig{}, ChunkingConfig: &types.ChunkingConfig{ChunkSize: 900}}
	save := func() error {
		_, err := s.UpdateKnowledgeBase(context.Background(), "kb", "新名称", "描述", cfg, nil)
		return err
	}
	if err := save(); err == nil || r.writes != 0 || r.row.Name != "原名" || r.row.ChunkingConfig.ChunkSize != 768 {
		t.Fatalf("模型失败后出现写入: %v", err)
	}
	badRules := &types.KnowledgeBaseConfig{ChunkingConfig: &types.ChunkingConfig{
		ChunkSize: 900, ParserEngineRules: []types.ParserEngineRule{{Engine: "removed-parser", FileTypes: []string{"pdf"}}},
	}}
	if _, err := s.UpdateKnowledgeBase(context.Background(), "kb", "非法解析器", "描述", badRules, nil); err == nil || r.writes != 0 || r.row.Name != "原名" {
		t.Fatalf("invalid parser rule wrote partial config: %v %+v", err, r.row)
	}
	cfg.ChunkingConfig = nil
	id = "ok"
	if err := save(); err != nil {
		t.Fatal(err)
	}
	c := r.row.ChunkingConfig
	if r.writes != 1 || c.ChunkSize != 768 || c.ChunkOverlap != 68 || len(c.ParserEngineRules) != 1 || c.TableMetadataInstructions != "保留" || r.row.SummaryModelID != "ok" || r.row.Name != "新名称" {
		t.Fatalf("更新丢失字段: %+v", r.row)
	}
}

func TestImagePipelineConfigRejectsUnknownAndInvalidParamsAsBadRequest(t *testing.T) {
	s := knowledgeBaseService{}
	for _, cfg := range []types.ImageProcessingConfig{
		{ImagePipelineID: "missing-pipeline"},
		{ImagePipelineID: "default", ImagePipelineParams: map[string]any{
			"default.caption_enabled": false,
			"default.ocr_enabled":     false,
		}},
		{ImagePipelineID: "caption_ocr"},
	} {
		err := s.validateImagePipelineConfig(context.Background(), &types.KnowledgeBase{ID: "kb", ImageProcessingConfig: cfg})
		appErr, ok := err.(*apperrors.AppError)
		if !ok || appErr.HTTPCode != 400 {
			t.Fatalf("expected HTTP 400 for %+v, got %#v", cfg, err)
		}
	}
	for _, id := range []string{"", "default", "smartocr"} {
		if err := s.validateImagePipelineConfig(context.Background(), &types.KnowledgeBase{
			ID: "kb", ImageProcessingConfig: types.ImageProcessingConfig{ImagePipelineID: id},
		}); err != nil {
			t.Fatalf("valid pipeline %q rejected: %v", id, err)
		}
	}
}
