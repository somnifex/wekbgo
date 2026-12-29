package interfaces

import (
	"context"

	"github.com/somnifex/wekbgo/internal/types"
)

// GraphSearchRepository is separate from the agent retrieval contract: the
// public API needs isolated entities, bounded fields and explicit cap metadata.
type GraphSearchRepository interface {
	OverviewGraph(context.Context, types.NameSpace) (*types.GraphSearchCandidates, error)
	SearchGraph(context.Context, types.NameSpace, string) (*types.GraphSearchCandidates, error)
}

// GraphSearchEvidenceRepository reads validated, bounded source content.
type GraphSearchEvidenceRepository interface {
	GetGraphSourceChunks(context.Context, string, []string) ([]types.GraphSearchSourceChunk, error)
}

// GraphSearchService requires an exact KB grant before any graph/database read.
type GraphSearchService interface {
	Overview(context.Context, *types.KnowledgeBase) (*types.GraphSearchResult, error)
	Search(context.Context, *types.KnowledgeBase, types.GraphSearchRequest) (*types.GraphSearchResult, error)
}
