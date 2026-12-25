package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/models/asr"
	"github.com/somnifex/wekbgo/internal/models/chat"
	"github.com/somnifex/wekbgo/internal/models/embedding"
	"github.com/somnifex/wekbgo/internal/models/rerank"
	"github.com/somnifex/wekbgo/internal/models/utils/ollama"
	"github.com/somnifex/wekbgo/internal/models/vlm"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/somnifex/wekbgo/internal/utils"
)

// ErrModelNotFound is returned when a model cannot be found in the repository
var ErrModelNotFound = errors.New("model not found")

var errModelInactive = errors.New("model is not active")

// modelService implements the model service interface
type modelService struct {
	settings      interfaces.SystemSettingRepository
	repo          interfaces.ModelRepository
	channels      interfaces.ModelChannelRepository
	kbRepo        interfaces.KnowledgeBaseRepository
	ollamaService *ollama.OllamaService
	pooler        embedding.EmbedderPooler
}

// NewModelService creates a new model service instance
func NewModelService(settings interfaces.SystemSettingRepository,
	repo interfaces.ModelRepository, channels interfaces.ModelChannelRepository,
	kbRepo interfaces.KnowledgeBaseRepository,
	ollamaService *ollama.OllamaService,
	pooler embedding.EmbedderPooler,

) interfaces.ModelService {
	return &modelService{
		settings: settings,
		repo:     repo, channels: channels,
		kbRepo:        kbRepo,
		ollamaService: ollamaService,
		pooler:        pooler,
	}
}

func (s *modelService) CreateModel(ctx context.Context, m *types.Model) error {
	results, err := s.AddChannelModels(ctx, m.ChannelID, []*types.Model{m})
	if err != nil {
		return err
	}
	if results[0] != "" {
		return apperrors.NewBadRequestError(results[0])
	}
	return nil
}

// Invalid and duplicate rows are reported by index. All accepted rows commit together.
func (s *modelService) AddChannelModels(ctx context.Context, id string, rows []*types.Model) ([]string, error) {
	if id == "" || len(rows) == 0 || len(rows) > 200 {
		return nil, apperrors.NewBadRequestError("channel and 1-200 models required")
	}
	results := make([]string, len(rows))
	err := s.channels.WithLock(ctx, id, func(c *types.ModelChannel, _ interfaces.ModelChannelRepository, repo interfaces.ModelRepository) error {
		if c.Status != "active" {
			return apperrors.NewConflictError("channel disabled")
		}
		existing, err := repo.ListByChannel(ctx, id)
		if err != nil {
			return err
		}
		type key struct {
			kind types.ModelType
			name string
		}
		seen := map[key]bool{}
		for _, m := range existing {
			seen[key{m.Type, m.Name}] = true
		}
		for i, m := range rows {
			if err := BindModelChannel(c, m); err != nil {
				results[i] = err.Error()
				continue
			}
			if err := checkSignedRerankChannelMix(c, existing, m.Type); err != nil {
				results[i] = err.Error()
				continue
			}
			k := key{m.Type, m.Name}
			if seen[k] {
				results[i] = "duplicate model"
				continue
			}
			seen[k] = true
			existing = append(existing, m)
			m.Status = types.ModelStatusActive
			if c.Source == types.ModelSourceLocal {
				m.Status = types.ModelStatusDownloading
			}
			if err := repo.Create(ctx, m); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i, m := range rows {
		if results[i] == "" && m.Status == types.ModelStatusDownloading {
			s.downloadModelAsync(ctx, m)
		}
	}
	return results, nil
}

func (s *modelService) CopyModel(ctx context.Context, sourceID, displayName string) (*types.Model, error) {
	sourceID = strings.TrimSpace(sourceID)
	if sourceID == "" {
		return nil, apperrors.NewBadRequestError("model ID cannot be empty")
	}
	displayName = strings.TrimSpace(utils.SanitizeForLog(displayName))
	if displayName == "" {
		return nil, apperrors.NewBadRequestError("display name is required")
	}
	if utf8.RuneCountInString(displayName) > types.ModelDisplayNameMaxLen {
		return nil, apperrors.NewBadRequestError("display name is too long")
	}

	source, err := s.repo.GetByID(ctx, sourceID)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"model_id": sourceID,
		})
		return nil, err
	}
	if source == nil {
		return nil, ErrModelNotFound
	}
	if source.IsBuiltin {
		return nil, apperrors.NewBadRequestError("builtin models cannot be copied")
	}

	params, err := cloneModelParameters(source.Parameters.ModelOnly())
	if err != nil {
		return nil, err
	}
	model := &types.Model{

		ChannelID: source.ChannelID, Name: source.Name,
		DisplayName: displayName,
		Type:        source.Type,
		Source:      source.Source,
		Description: source.Description,
		Parameters:  params,
	}
	logger.Infof(ctx, "Copying model %s as %q", source.ID, displayName)

	err = s.channels.WithLock(ctx, source.ChannelID, func(c *types.ModelChannel, _ interfaces.ModelChannelRepository, repo interfaces.ModelRepository) error {
		if c.Status != "active" {
			return apperrors.NewConflictError("channel disabled")
		}
		if err := BindModelChannel(c, model); err != nil {
			return apperrors.NewBadRequestError(err.Error())
		}
		model.Status = types.ModelStatusActive
		if model.Source == types.ModelSourceLocal && source.Status != types.ModelStatusActive {
			model.Status = types.ModelStatusDownloading
		}
		return repo.Create(ctx, model)
	})
	if err != nil {
		return nil, err
	}
	if model.Status == types.ModelStatusDownloading {
		s.downloadModelAsync(ctx, model)
	}
	return model, nil
}

func (s *modelService) downloadModelAsync(ctx context.Context, model *types.Model) {
	logger.Infof(ctx, "Starting background download for model: %s", model.Name)
	snapshot := *model
	model = &snapshot
	newCtx := logger.CloneContext(ctx)
	go func() {
		logger.Info(newCtx, "Background download started")
		err := s.ollamaService.PullModel(newCtx, model.Name)
		if err != nil {
			logger.ErrorWithFields(newCtx, err, map[string]interface{}{
				"model_name": model.Name,
			})
			model.Status = types.ModelStatusDownloadFailed
		} else {
			logger.Infof(newCtx, "Model download completed successfully: %s", model.Name)
			model.Status = types.ModelStatusActive
		}
		logger.Infof(newCtx, "Updating model status to: %s", model.Status)
		s.repo.UpdateStatus(newCtx, model.ID, model.Status)
	}()
}

func cloneModelParameters(params types.ModelParameters) (types.ModelParameters, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return types.ModelParameters{}, err
	}
	var cloned types.ModelParameters
	if err := json.Unmarshal(raw, &cloned); err != nil {
		return types.ModelParameters{}, err
	}
	return cloned, nil
}

func (s *modelService) GetModelForEdit(ctx context.Context, id string) (*types.Model, error) {
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, ErrModelNotFound
	}
	return m, nil
}
func (s *modelService) GetModelByID(ctx context.Context, id string) (*types.Model, error) {
	m, err := s.GetModelForEdit(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.Status != types.ModelStatusActive || m.Channel == nil || m.Channel.Status != "active" {
		return nil, fmt.Errorf("%w: model or channel unavailable", errModelInactive)
	}
	return m, nil
}

func (s *modelService) ListModels(ctx context.Context) ([]*types.Model, error) {
	logger.Info(ctx, "Start listing models")

	// List models from repository with no additional filters
	models, err := s.repo.List(ctx, "", "")
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{})
		return nil, err
	}
	for _, m := range models {
		if m.Channel == nil || m.Channel.Status != "active" {
			m.Status = "disabled"
		}
	}
	// GetModelByID is left alone: its result is written back by UpdateModel,
	// and this overlay must never be persisted.
	if settings := readSetting[types.DefaultSettings](ctx, s.settings, ModelDefaultsKey); settings != nil {
		settings.ApplyModelDefaults(models)
	}

	logger.Infof(ctx, "Retrieved %d models successfully", len(models))
	return models, nil
}

func (s *modelService) ListModelsByChannel(ctx context.Context, channelID string) ([]*types.Model, error) {
	ch, err := s.channels.Get(ctx, channelID)
	if err != nil {
		return nil, err
	}
	models, err := s.repo.ListByChannel(ctx, channelID)
	if err != nil {
		return nil, err
	}
	for _, m := range models {
		m.BindChannel(ch)
		if ch.Status != "active" {
			m.Status = "disabled"
		}
	}
	if settings := readSetting[types.DefaultSettings](ctx, s.settings, ModelDefaultsKey); settings != nil {
		settings.ApplyModelDefaults(models)
	}
	return models, nil
}

// UpdateModel updates an existing model in the repository
func (s *modelService) UpdateModel(ctx context.Context, model *types.Model) error {
	logger.Info(ctx, "Start updating model")
	logger.Infof(ctx, "Updating model ID: %s, name: %s", model.ID, model.Name)

	existingModel, err := s.repo.GetByID(ctx, model.ID)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"model_id": model.ID,
		})
		return err
	}
	if existingModel != nil && existingModel.IsBuiltin {
		if !types.IsSystemAdminFromContext(ctx) {
			logger.Warnf(ctx, "Non-system-admin attempted to update builtin model: %s", model.ID)
			return apperrors.NewForbiddenError("only system administrators can update builtin models")
		}
		// A UI edit is an explicit runtime override. Clear YAML ownership so
		// the startup reconciler does not silently replace the saved values.

		model.IsBuiltin = true
		model.ManagedBy = ""
	}

	if existingModel == nil {
		return ErrModelNotFound
	}
	return s.channels.WithLock(ctx, model.ChannelID, func(c *types.ModelChannel, _ interfaces.ModelChannelRepository, repo interfaces.ModelRepository) error {
		if existingModel.ChannelID != c.ID && c.Status != "active" {
			return apperrors.NewConflictError("channel disabled")
		}
		if existingModel.Source != c.Source {
			return apperrors.NewBadRequestError("incompatible model source")
		}
		if err := BindModelChannel(c, model); err != nil {
			return apperrors.NewBadRequestError(err.Error())
		}
		rows, err := repo.ListByChannel(ctx, c.ID)
		if err != nil {
			return err
		}
		var siblings []*types.Model
		for _, row := range rows {
			if row.ID == model.ID {
				continue
			}
			if row.Type == model.Type && row.Name == model.Name {
				return apperrors.NewConflictError("duplicate model")
			}
			siblings = append(siblings, row)
		}
		if err := checkSignedRerankChannelMix(c, siblings, model.Type); err != nil {
			return apperrors.NewBadRequestError(err.Error())
		}
		return repo.Update(ctx, model)
	})
}

func checkSignedRerankChannelMix(c *types.ModelChannel, existing []*types.Model, kind types.ModelType) error {
	if c.Provider != "lkeap" && c.Provider != "volcengine" {
		return nil
	}
	hasSecret := strings.TrimSpace(c.Secrets.AppSecret) != ""
	if hasSecret && kind != types.ModelTypeRerank {
		return fmt.Errorf("signed rerank channels for %s cannot host %s models", c.Provider, kind)
	}
	for _, m := range existing {
		if (m.Type == types.ModelTypeRerank) != (kind == types.ModelTypeRerank) {
			return fmt.Errorf("%s rerank models use separate signing credentials and must use a dedicated channel", c.Provider)
		}
	}
	return nil
}

// DeleteModel removes a model from the repository
func (s *modelService) DeleteModel(ctx context.Context, id string) error {
	logger.Info(ctx, "Start deleting model")
	logger.Infof(ctx, "Deleting model ID: %s", id)

	// Check if the model is builtin - builtin models cannot be deleted
	existingModel, err := s.repo.GetByID(ctx, id)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"model_id": id,
		})
		return err
	}
	if existingModel == nil {
		return ErrModelNotFound
	}
	if existingModel.IsBuiltin {
		logger.Warnf(ctx, "Attempted to delete builtin model: %s", id)
		return apperrors.NewBadRequestError("builtin models cannot be deleted")
	}

	usage, err := s.getModelUsageDetails(ctx, id)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"model_id": id,
		})
		return err
	}
	if usage.InUse() {
		kbCount := usage.KnowledgeBaseTotal
		if kbCount == 0 {
			kbCount = int64(len(usage.KnowledgeBases))
		}
		agentCount := usage.AgentTotal
		if agentCount == 0 {
			agentCount = int64(len(usage.Agents))
		}
		memoryInUse := len(usage.LongTermMemory.Bindings) > 0
		logger.Warnf(ctx, "Model %s is in use: kb=%d agent=%d memory=%t", id, kbCount, agentCount, memoryInUse)
		return apperrors.NewModelInUseError(
			formatModelInUseMessage(kbCount, agentCount, memoryInUse),
			usage,
		)
	}

	// Delete model from repository
	err = s.repo.Delete(ctx, id)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"model_id": id,
		})
		return err
	}

	logger.Infof(ctx, "Model deleted successfully: %s", id)
	return nil
}

func (s *modelService) getModelUsageDetails(
	ctx context.Context, modelID string,
) (types.ModelUsageDetails, error) {
	details := types.ModelUsageDetails{
		KnowledgeBases: make([]types.ModelUsageResource, 0),
		Agents:         make([]types.ModelUsageResource, 0),
		LongTermMemory: types.ModelUsageMemory{Bindings: make([]types.ModelUsageBinding, 0)},
	}

	kbCount, err := s.kbRepo.CountByModelID(ctx, modelID)
	if err != nil {
		return details, err
	}
	details.KnowledgeBaseTotal = kbCount
	if kbCount > 0 {
		details.KnowledgeBases, err = s.kbRepo.ListModelUsages(ctx, modelID)
		if err != nil {
			return details, err
		}
		if details.KnowledgeBases == nil {
			details.KnowledgeBases = make([]types.ModelUsageResource, 0)
		}
	}

	return details, nil
}

// GetEmbeddingModel retrieves and initializes an embedding model instance
// Takes a model ID and returns an Embedder interface implementation
func (s *modelService) GetEmbeddingModel(ctx context.Context, modelId string) (embedding.Embedder, error) {
	// Get the model details
	model, err := s.GetModelByID(ctx, modelId)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"model_id": modelId,
		})
		return nil, err
	}

	logger.Infof(ctx, "Getting embedding model: %s, source: %s", model.Name, model.Source)

	embedder, err := embedding.NewEmbedder(embedding.ConfigFromModel(model), s.pooler, s.ollamaService)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"model_id":   model.ID,
			"model_name": model.Name,
		})
		return nil, err
	}

	logger.Info(ctx, "Embedding model initialized successfully")
	return embedder, nil
}

// GetRerankModel retrieves and initializes a reranking model instance
// Takes a model ID and returns a Reranker interface implementation
func (s *modelService) GetRerankModel(ctx context.Context, modelId string) (rerank.Reranker, error) {
	// Get the model details
	model, err := s.GetModelByID(ctx, modelId)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"model_id": modelId,
		})
		return nil, err
	}

	logger.Infof(ctx, "Getting rerank model: %s, source: %s", model.Name, model.Source)

	reranker, err := rerank.NewReranker(rerank.ConfigFromModel(model, model.Parameters.AppSecret))
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"model_id":   model.ID,
			"model_name": model.Name,
		})
		return nil, err
	}

	logger.Info(ctx, "Rerank model initialized successfully")
	return reranker, nil
}

// GetChatModel retrieves and initializes a chat model instance
// Takes a model ID and returns a Chat interface implementation
func (s *modelService) GetChatModel(ctx context.Context, modelId string) (chat.Chat, error) {
	model, err := s.GetModelByID(ctx, modelId)
	if err != nil {
		return nil, err
	}
	chatModel, err := chat.NewChat(chat.ConfigFromModel(model), s.ollamaService)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"model_id":   model.ID,
			"model_name": model.Name,
		})
		return nil, err
	}

	return chatModel, nil
}

// GetVLMModel retrieves and initializes a vision language model instance.
func (s *modelService) GetVLMModel(ctx context.Context, modelId string) (vlm.VLM, error) {
	model, err := s.GetModelByID(ctx, modelId)
	if err != nil {
		return nil, err
	}
	vlmModel, err := vlm.NewVLM(vlm.ConfigFromModel(model), s.ollamaService)
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"model_id":   model.ID,
			"model_name": model.Name,
		})
		return nil, err
	}

	return vlmModel, nil
}

// GetASRModel retrieves and initializes an automatic speech recognition model instance.
func (s *modelService) GetASRModel(ctx context.Context, modelId string) (asr.ASR, error) {
	model, err := s.GetModelByID(ctx, modelId)
	if err != nil {
		return nil, err
	}
	sttModel, err := asr.NewASR(asr.ConfigFromModel(model))
	if err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"model_id":   model.ID,
			"model_name": model.Name,
		})
		return nil, err
	}

	return sttModel, nil
}

func formatModelInUseMessage(kbCount, agentCount int64, memory bool) string {
	var parts []string
	if kbCount > 0 {
		parts = append(parts, fmt.Sprintf("%d knowledge base(s)", kbCount))
	}
	if agentCount > 0 {
		parts = append(parts, fmt.Sprintf("%d agent(s)", agentCount))
	}
	if memory {
		parts = append(parts, "long-term memory")
	}
	joined := strings.Join(parts, " and ")
	return fmt.Sprintf(
		"model is used by %s; reconfigure or remove those references before deleting",
		joined,
	)
}
