package access

import (
	"testing"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestSearchScopeActionProjection(t *testing.T) {
	ctx := libraryContext("user", "kb")
	kb := &types.KnowledgeBase{ID: "kb"}
	require.Contains(t, PermissionView(ctx, kb)["allowed_actions"], policy.SearchExecute)
	ctx.Value(policyKey{}).(*requestPolicy).settings["kb"] = InitialSettings([]string{"other"})
	require.NotContains(t, PermissionView(ctx, kb)["allowed_actions"], policy.SearchExecute)
}
