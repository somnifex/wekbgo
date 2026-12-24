package dto

import (
	"context"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestIntegrationSecrets(t *testing.T) {
	ctx := context.Background()
	require.False(t, CanViewIntegrationSecrets(ctx))
	ctx = context.WithValue(ctx, types.SystemAdminContextKey, true)
	require.True(t, CanViewIntegrationSecrets(ctx))
	for _, scope := range []types.APIKeyScopeType{types.APIKeyScopeApplication, types.APIKeyScopePlatform} {
		require.False(t, CanViewIntegrationSecrets(types.WithAPIKeyScope(ctx, types.APIKeyScope{KeyID: 1, ScopeType: scope})))
	}
}
