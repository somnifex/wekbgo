package retriever

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/models/embedding"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

type rejectedEmbedder struct {
	embedding.Embedder
	err error
}

func (m rejectedEmbedder) Embed(context.Context, string) ([]float32, error) { return nil, m.err }

func TestEmbeddingRejection(t *testing.T) {
	cause := &api.HTTPError{StatusCode: 401}
	err := fmt.Errorf("embed: %w", cause)
	repo := &windowRepository{seen: map[string]bool{}}
	service := &KeywordsVectorHybridRetrieveEngineService{indexRepository: repo}
	kinds := []types.RetrieverType{types.VectorRetrieverType}
	one := service.Index(t.Context(), rejectedEmbedder{err: err}, windowRows(1)[0], kinds)
	batch := &windowEmbedder{repo: repo, failCall: 2, err: err}
	many := service.BatchIndex(t.Context(), batch, windowRows(437), kinds)
	for _, got := range []error{one, many} {
		require.ErrorIs(t, got, ErrPermanentEmbedding)
		require.ErrorIs(t, got, cause)
	}
	require.Equal(t, 2, batch.calls)
	require.Equal(t, 200, repo.saved)
	for _, status := range []int{408, 429, 503} {
		problem := &api.HTTPError{StatusCode: status}
		require.Same(t, problem, embeddingError(problem))
	}
	require.NotErrorIs(t, embeddingError(fmt.Errorf("401")), ErrPermanentEmbedding)
}

func TestEmbeddingRetryDelay(t *testing.T) {
	for _, cause := range []error{&api.HTTPError{StatusCode: 408}, &api.HTTPError{StatusCode: 429}, &api.HTTPError{StatusCode: 503}, fmt.Errorf("connection closed")} {
		synctest.Test(t, func(t *testing.T) {
			embedder := &windowEmbedder{failCall: 1, err: cause}
			start := time.Now()
			_, err := batchEmbedWithBackoff(t.Context(), embedder, []string{"input"})
			require.ErrorIs(t, err, cause)
			require.Equal(t, 5, embedder.calls)
			require.Equal(t, 3*time.Second, time.Since(start))
		})
	}
}
