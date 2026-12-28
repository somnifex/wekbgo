package service

import (
	"errors"
	"fmt"
	"testing"

	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/application/service/retriever"
	"github.com/stretchr/testify/require"
)

func TestKnowledgeReembedTaskErrorRetryClassification(t *testing.T) {
	unsupported := fmt.Errorf("knowledge doc: %w", retriever.ErrChunkIndexRebuildUnsupported)
	require.ErrorIs(t, knowledgeReembedTaskError([]error{unsupported}), asynq.SkipRetry)
	require.ErrorIs(t, knowledgeReembedTaskError([]error{unsupported}), retriever.ErrChunkIndexRebuildUnsupported)

	transient := errors.New("temporary database failure")
	mixed := knowledgeReembedTaskError([]error{unsupported, transient})
	require.ErrorIs(t, mixed, transient)
	require.ErrorIs(t, mixed, retriever.ErrChunkIndexRebuildUnsupported)
	require.NotErrorIs(t, mixed, asynq.SkipRetry)
	require.NoError(t, knowledgeReembedTaskError(nil))
}
