// Package interfaces defines the interface contracts between different system components
// Through interface definitions, business logic can be decoupled from specific implementations,
// improving code testability and maintainability
// Knowledge base related interfaces are used to manage knowledge base resources and their contents
package interfaces

import (
	"context"

	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
)

// KnowledgeBaseService defines the knowledge base service interface
// Provides high-level operations for knowledge base creation, querying, updating, deletion, and content searching
type KnowledgeBaseService interface {
	// CreateKnowledgeBase creates a new knowledge base
	// Parameters:
	//   - ctx: Context information, carrying request tracking, user identity, etc.
	//   - kb: Knowledge base object containing basic information
	// Returns:
	//   - Created knowledge base object (including automatically generated ID)
	//   - Possible errors such as insufficient permissions, duplicate names, etc.
	CreateKnowledgeBase(ctx context.Context, kb *types.KnowledgeBase) (*types.KnowledgeBase, error)

	// GetKnowledgeBaseByID retrieves knowledge base information by ID
	// Parameters:
	//   - ctx: Context information
	//   - id: Unique identifier of the knowledge base
	// Returns:
	//   - Knowledge base object, if found
	//   - Possible errors such as not existing, insufficient permissions, etc.
	GetKnowledgeBaseByID(ctx context.Context, id string) (*types.KnowledgeBase, error)

	GetKnowledgeBaseByIDOnly(ctx context.Context, id string) (*types.KnowledgeBase, error)

	GetKnowledgeBasesByIDsOnly(ctx context.Context, ids []string) ([]*types.KnowledgeBase, error)

	FillKnowledgeBaseCounts(ctx context.Context, kb *types.KnowledgeBase) error

	ListKnowledgeBases(ctx context.Context) ([]*types.KnowledgeBase, error)

	// UpdateKnowledgeBase updates knowledge base information
	// Parameters:
	//   - ctx: Context information
	//   - id: Unique identifier of the knowledge base
	//   - name: New knowledge base name
	//   - description: New knowledge base description
	//   - config: Knowledge base configuration, including chunking strategy, vectorization settings, etc.
	//   - vlmConfig: Optional multimodal (vision) config; nil means no change
	// Returns:
	//   - Updated knowledge base object
	//   - Possible errors such as not existing, insufficient permissions, etc.
	UpdateKnowledgeBase(ctx context.Context,
		id string, name string, description string, config *types.KnowledgeBaseConfig, vlmConfig *types.VLMConfig,
	) (*types.KnowledgeBase, error)

	// DeleteKnowledgeBase deletes a knowledge base
	// Parameters:
	//   - ctx: Context information
	//   - id: Unique identifier of the knowledge base
	// Returns:
	//   - Possible errors such as not existing, insufficient permissions, etc.
	DeleteKnowledgeBase(ctx context.Context, id string) error

	ProcessAssociationBuild(context.Context, *asynq.Task) error
	DispatchAssociations(context.Context)
	Association(context.Context, string, string, string, types.AssociationRequest) (any, error)
	ProcessRetrievalEvaluation(context.Context, *asynq.Task) error
	DispatchEvaluations(context.Context)
	Evaluation(context.Context, string, string, string, types.EvaluationInput) (any, error)
	EntityMappings(context.Context, string, string, types.EntityMapping) ([]types.EntityMapping, error)
	RetrievalIndex(context.Context, string, string, string) (any, error)
	UnifiedSearch(context.Context, types.UnifiedQuery) (*types.UnifiedResult, error)
	// HybridSearch performs hybrid search (vector + keywords) in the knowledge base
	// Parameters:
	//   - ctx: Context information
	//   - id: Unique identifier of the knowledge base
	//   - params: Search parameters, including query text, thresholds, etc.
	// Returns:
	//   - List of search results, sorted by relevance
	//   - Possible errors such as not existing, insufficient permissions, search engine errors, etc.
	HybridSearch(ctx context.Context, id string, params types.SearchParams) ([]*types.SearchResult, error)

	// HybridSearchWithRerank is HybridSearch plus the optional rerank stage
	// requested by params.Rerank, returning rerank diagnostics beside the
	// results. It serves the hybrid-search API; internal callers rerank on
	// their own and use HybridSearch.
	HybridSearchWithRerank(ctx context.Context, id string, params types.SearchParams) (*types.RetrievalResult, error)

	// GetQueryEmbedding computes the query embedding using the embedding model
	// associated with the given knowledge base. This allows callers to pre-compute
	// and reuse embeddings across multiple KBs that share the same model and
	// vector space.
	GetQueryEmbedding(ctx context.Context, kbID string, queryText string) ([]float32, error)

	ResolveEmbeddingModelKeys(ctx context.Context, kbs []*types.KnowledgeBase) map[string]string

	// CopyKnowledgeBase copies a knowledge base
	// Parameters:
	//   - ctx: Context information
	//   - sourceID: Source knowledge base ID
	//   - targetID: Target knowledge base ID
	// Returns:
	//   - Copied knowledge base object
	//   - Possible errors such as not existing, insufficient permissions, etc.
	CopyKnowledgeBase(ctx context.Context, src string, dst string) (*types.KnowledgeBase, *types.KnowledgeBase, error)

	// DuplicateKnowledgeBase creates a new settings-only knowledge base duplicate.
	// It does not copy knowledge entries, chunks, FAQ rows, wiki pages, indexes,
	// data sources, shares, pins, or task state. A new UUID is always generated.
	DuplicateKnowledgeBase(ctx context.Context, src string) (*types.KnowledgeBase, error)

	// GetRepository gets the knowledge base repository
	// Parameters:
	//   - ctx: Context with authentication and request information
	//
	// Returns:
	//   - interfaces.KnowledgeBaseRepository: Knowledge base repository
	GetRepository() KnowledgeBaseRepository

	// ProcessKBDelete handles async knowledge base deletion task
	// Parameters:
	//   - ctx: Context information
	//   - t: Asynq task containing KBDeletePayload
	// Returns:
	//   - Possible errors during deletion
	ProcessKBDelete(ctx context.Context, t *asynq.Task) error
	// ReadChunkImage reads the image a search result shows (the first image
	// of its image_info) from the storage of its knowledge base. The result
	// must come from a search the caller was authorized to run.
	ReadChunkImage(ctx context.Context, result *types.SearchResult) ([]byte, error)
}

// KnowledgeBaseRepository defines the knowledge base repository interface
// Responsible for knowledge base data persistence and retrieval,
// serving as a bridge between the service layer and data storage
type KnowledgeBaseRepository interface {
	// CreateKnowledgeBase creates a knowledge base record
	// Parameters:
	//   - ctx: Context information
	//   - kb: Knowledge base object
	// Returns:
	//   - Possible errors such as database connection failure, unique constraint conflicts, etc.
	CreateKnowledgeBase(ctx context.Context, kb *types.KnowledgeBase) error

	// GetKnowledgeBaseByID queries a knowledge base by ID
	// Parameters:
	//   - ctx: Context information
	//   - id: Knowledge base ID
	// Returns:
	//   - Knowledge base object, if found
	//   - Possible errors such as record not existing, database errors, etc.
	GetKnowledgeBaseByID(ctx context.Context, id string) (*types.KnowledgeBase, error)

	// GetKnowledgeBaseByIDs queries knowledge bases by multiple IDs
	// Parameters:
	//   - ctx: Context information
	//   - ids: List of knowledge base IDs
	// Returns:
	//   - List of knowledge base objects
	//   - Possible errors such as database errors, etc.
	GetKnowledgeBaseByIDs(ctx context.Context, ids []string) ([]*types.KnowledgeBase, error)

	// ListKnowledgeBases lists all knowledge bases in the system
	// Parameters:
	//   - ctx: Context information
	// Returns:
	//   - List of knowledge base objects
	//   - Possible errors such as database errors, etc.
	ListKnowledgeBases(ctx context.Context) ([]*types.KnowledgeBase, error)

	// UpdateKnowledgeBase updates a knowledge base record
	// Parameters:
	//   - ctx: Context information
	//   - kb: Knowledge base object containing update information
	// Returns:
	//   - Possible errors such as record not existing, database errors, etc.
	UpdateKnowledgeBase(ctx context.Context, kb *types.KnowledgeBase) error

	// DeleteKnowledgeBase deletes a knowledge base record
	// Parameters:
	//   - ctx: Context information
	//   - id: Knowledge base ID
	// Returns:
	//   - Possible errors such as record not existing, database errors, etc.
	DeleteKnowledgeBase(ctx context.Context, id string) error

	CountByVectorStoreID(ctx context.Context, db *gorm.DB, storeID string) (int64, error)

	CountByModelID(ctx context.Context, modelID string) (int64, error)
	// ListModelUsages returns the minimal active KB projections that reference
	// the model, with every matching binding merged per object. Implementations
	// must cap the result at types.ModelUsageListLimit; callers that need the
	// untruncated size should use CountByModelID.
	ListModelUsages(ctx context.Context, modelID string) ([]types.ModelUsageResource, error)
	// UpdateKnowledgeBaseGeneratedProfile writes only the generated_profile
	// column so a background regeneration never races a concurrent settings
	// save on the rest of the row.
	UpdateKnowledgeBaseGeneratedProfile(ctx context.Context, id string, profile *types.KnowledgeBaseProfile) error
}
