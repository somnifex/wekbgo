package access

import (
	"context"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestKBWriteConsumesOperationGrant(t *testing.T) {
	ctx := libraryContext("u", "a")
	a := &types.KnowledgeBase{ID: "a"}
	require.Error(t, RequireKBWrite(ctx, a))
	for _, required := range []types.KBPermission{types.KBRead, types.KBWrite} {
		grant, err := ResolveKB(ctx, a, required)
		require.NoError(t, err)
		require.Equal(t, required == types.KBWrite, RequireKBWrite(grant.Context(ctx), a) == nil)
	}
	_, err := WithKBTaskWrite(ctx, a)
	require.Error(t, err)
}
func TestKBTaskWriteIsExplicitAndBounded(t *testing.T) {
	base := context.Background()
	a := &types.KnowledgeBase{ID: "a"}
	ok, err := CheckPolicy(base, "a", policy.ContentEdit)
	require.NoError(t, err)
	require.False(t, ok)
	ctx, err := WithKBTaskWrite(base, a)
	require.NoError(t, err)
	require.NoError(t, RequireKBWrite(ctx, a))
	require.Error(t, RequireKBWrite(ctx, &types.KnowledgeBase{ID: "b"}))
	ok, err = CheckPolicy(ctx, "a", policy.MemberManage)
	require.NoError(t, err)
	require.False(t, ok)
}
