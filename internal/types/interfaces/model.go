package interfaces

import (
	"context"

	"github.com/somnifex/wekbgo/internal/models/asr"
	"github.com/somnifex/wekbgo/internal/models/chat"
	"github.com/somnifex/wekbgo/internal/models/embedding"
	"github.com/somnifex/wekbgo/internal/models/rerank"
	"github.com/somnifex/wekbgo/internal/models/vlm"
	"github.com/somnifex/wekbgo/internal/types"
)

// ModelService defines the model service interface
type ModelService interface {
	// CreateModel creates a model
	CreateModel(ctx context.Context, model *types.Model) error
	CopyModel(ctx context.Context, sourceID, displayName, channelID, name string) (*types.Model, error)
	// GetModelByID gets a model by ID
	GetModelByID(ctx context.Context, id string) (*types.Model, error)
	// ListModels lists all models
	ListModels(ctx context.Context) ([]*types.Model, error)
	// ListModelsByChannel lists models bound to one channel
	ListModelsByChannel(ctx context.Context, channelID string) ([]*types.Model, error)
	// UpdateModel updates a model
	UpdateModel(ctx context.Context, model *types.Model) error
	// DeleteModel deletes a model
	DeleteModel(ctx context.Context, id string) error

	GetModelForEdit(ctx context.Context, id string) (*types.Model, error)
	AddChannelModels(ctx context.Context, id string, models []*types.Model) ([]string, error)
	// GetEmbeddingModel gets an embedding model
	GetEmbeddingModel(ctx context.Context, modelId string) (embedding.Embedder, error)
	// GetRerankModel gets a rerank model
	GetRerankModel(ctx context.Context, modelId string) (rerank.Reranker, error)
	// GetChatModel gets a chat model
	GetChatModel(ctx context.Context, modelId string) (chat.Chat, error)
	// GetVLMModel gets a vision language model
	GetVLMModel(ctx context.Context, modelId string) (vlm.VLM, error)
	// GetASRModel gets an automatic speech recognition model
	GetASRModel(ctx context.Context, modelId string) (asr.ASR, error)
}

// ModelRepository defines the model repository interface
type ModelRepository interface {
	// Create creates a model
	Create(ctx context.Context, model *types.Model) error
	// GetByID gets a model by ID
	GetByID(ctx context.Context, id string) (*types.Model, error)
	// List lists all models
	List(
		ctx context.Context,

		modelType types.ModelType,
		source types.ModelSource,
	) ([]*types.Model, error)
	ListByChannel(ctx context.Context, id string) ([]*types.Model, error)
	UpdateStatus(ctx context.Context, id string, status types.ModelStatus) error
	// Update updates a model
	Update(ctx context.Context, model *types.Model) error
	// Delete deletes a model
	Delete(ctx context.Context, id string) error
	// ClearDefaultByType clears the default flag for all models of a specific type
	// optionally excluding a specific model ID.
	ClearDefaultByType(ctx context.Context, modelType types.ModelType, excludeID string) error
}
