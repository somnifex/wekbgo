package file

import (
	"context"
	"fmt"
	"strings"

	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

// ResolveTenantFileService resolves a file service from the selected tenant
// storage instance. It never substitutes a process-wide file service.
func ResolveTenantFileService(
	ctx context.Context,
	logTag string,
	tenant *types.Tenant,
	backendID, provider, absDir string,
	storageResolver interfaces.StorageBackendResolver,
) (fileSvc interfaces.FileService, resolvedProvider string, ok bool) {
	if tenant == nil || storageResolver == nil || strings.TrimSpace(backendID) == "" {
		return nil, "", false
	}
	fileSvc, resolvedProvider, err := storageResolver.ResolveFileService(ctx, tenant, backendID, provider, absDir)
	if err == nil && fileSvc != nil {
		return fileSvc, resolvedProvider, true
	}
	if err == nil {
		err = fmt.Errorf("storage resolver returned no file service")
	}

	logger.Warnf(
		ctx,
		"[Router] %s resolve file service failed: tenant_id=%d provider=%s err=%v",

		logTag,
		tenant.ID,
		provider,
		err,
	)
	return nil, "", false
}
