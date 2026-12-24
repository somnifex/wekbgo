package file

import (
	"context"
	"fmt"
	"strings"

	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

// storage instance. It never substitutes a process-wide file service.
func ResolveInstanceFileService(
	ctx context.Context,
	logTag string,

	backendID, provider, absDir string,
	storageResolver interfaces.StorageBackendResolver,
) (fileSvc interfaces.FileService, resolvedProvider string, ok bool) {
	if storageResolver == nil || strings.TrimSpace(backendID) == "" {
		return nil, "", false
	}
	fileSvc, resolvedProvider, err := storageResolver.ResolveFileService(ctx, backendID, provider, absDir)
	if err == nil && fileSvc != nil {
		return fileSvc, resolvedProvider, true
	}
	if err == nil {
		err = fmt.Errorf("storage resolver returned no file service")
	}

	logger.Warnf(
		ctx,
		"[Router] %s resolve file service failed: provider=%s err=%v",

		logTag,

		provider,
		err,
	)
	return nil, "", false
}
