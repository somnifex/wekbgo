package interfaces

import (
	"context"
	"io"
	"mime/multipart"

	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/types"
)

type DocumentUpdates interface {
	CreateDetectedFile(context.Context, string, *multipart.FileHeader, map[string]string, *bool, string, []string, string, *types.KnowledgeProcessOverrides, types.DocumentDetection) (*types.Knowledge, error)
	ProcessDocumentDetection(context.Context, *asynq.Task) error
	MaintainDocumentVersions(context.Context)
	DispatchDocumentDetections(context.Context)
	DetectDocuments(context.Context, string, types.DocumentDetection) (int64, error)
	ListDocumentUpdates(context.Context, string, string, types.UpdateFilter) (any, error)
	CompareDocuments(context.Context, string, string, string) (any, error)
	ResolveDocumentUpdates(context.Context, string, types.UpdateDecision) (any, error)
	ListDocumentVersions(context.Context, string, string, int, int) (any, error)
	DownloadDocumentVersion(context.Context, string, string, int) (io.ReadCloser, string, error)
	RestoreDocumentVersion(context.Context, string, string, int, string) (any, error)
}
