package dto

import (
	"context"

	"github.com/somnifex/wekbgo/internal/types"
)

func CanViewIntegrationSecrets(ctx context.Context) bool {
	_, key := types.APIKeyScopeFromContext(ctx)
	return !key && types.IsSystemAdminFromContext(ctx)
}
