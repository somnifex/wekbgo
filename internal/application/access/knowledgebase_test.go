package access

import (
	"context"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestResolveKBPermissionMatrix(t *testing.T) {
	ctx := libraryContext("owner", "a", "b")
	a := &types.KnowledgeBase{ID: "a", CreatorID: "creator"}
	b := &types.KnowledgeBase{ID: "b"}
	for _, uid := range []string{"owner", "creator", "stranger"} {
		user := context.WithValue(ctx, types.UserIDContextKey, uid)
		user = context.WithValue(user, types.SystemAdminContextKey, true)
		user = types.WithPrincipal(user, types.Principal{Type: types.PrincipalWebUser, ID: uid})
		for _, level := range []types.KBPermission{types.KBRead, types.KBWrite, types.KBManage} {
			_, err := ResolveKB(user, a, level)
			require.Equal(t, uid == "owner", err == nil)
		}
	}
	_, err := ResolveKB(ctx, nil, types.KBRead)
	require.ErrorIs(t, err, ErrNotFound)
	_, err = ResolveKB(context.Background(), a, types.KBRead)
	require.ErrorIs(t, err, ErrForbidden)
	require.NoError(t, AuthorizeKBAccess(ctx, []*types.KnowledgeBase{a, b}))
	ctx.Value(policyKey{}).(*requestPolicy).settings["b"] = InitialSettings([]string{"other"})
	require.Error(t, AuthorizeKBAccess(ctx, []*types.KnowledgeBase{a, b}))
	key := types.WithAPIKeyScope(ctx, types.APIKeyScope{KeyID: 1})
	_, err = ResolveKB(key, a, types.KBRead)
	require.Error(t, err)
}
