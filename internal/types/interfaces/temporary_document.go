package interfaces

import (
	"context"
	"io"
	"time"

	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/types"
)

type TemporaryDocumentRepository interface {
	Create(ctx context.Context, document *types.TemporaryDocument) error
	GetByID(ctx context.Context, documentID string) (*types.TemporaryDocument, error)
	GetScoped(ctx context.Context, sessionID, documentID string) (*types.TemporaryDocument, error)
	ListScoped(ctx context.Context, sessionID string) ([]*types.TemporaryDocument, error)
	MarkProcessing(ctx context.Context, documentID string, startedAt time.Time) error
	MarkReady(ctx context.Context, documentID, content string, chunks, imageRefs, metadata types.JSON, tokenCount, chunkCount int, readyAt time.Time) error
	MarkFailed(ctx context.Context, documentID, message string) error
	DeleteScoped(ctx context.Context, sessionID, documentID string) error
	ListExpired(ctx context.Context, before time.Time, limit int) ([]*types.TemporaryDocument, error)
}

type TemporaryDocumentService interface {
	Create(ctx context.Context, sessionID, fileName, mimeType string, fileSize int64, reader io.Reader, options types.TemporaryDocumentCreateOptions) (*types.TemporaryDocument, error)
	Get(ctx context.Context, sessionID, documentID string) (*types.TemporaryDocument, error)
	OpenFile(ctx context.Context, sessionID, documentID string) (io.ReadCloser, string, error)
	List(ctx context.Context, sessionID string) ([]*types.TemporaryDocument, error)
	Delete(ctx context.Context, sessionID, documentID string) error
	ResolveForPrompt(ctx context.Context, sessionID string, documentIDs []string, query string) (*types.TemporaryDocumentPromptResult, error)
	DescribeForAgent(ctx context.Context, sessionID string,
		documentIDs []string) (*types.TemporaryDocumentPromptResult, error)
	Process(ctx context.Context, task *asynq.Task) error
	CleanupExpired(ctx context.Context) error
}
