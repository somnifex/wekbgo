package access

import (
	"context"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"testing"
)

func libraryContext(uid string, ids ...string) context.Context {
	ctx := context.WithValue(context.Background(), types.UserIDContextKey, uid)
	ctx = types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalWebUser, ID: uid})
	ctx = WithPolicy(ctx, PermissionStore{DB: &gorm.DB{}}, policy.KBView)
	p := ctx.Value(policyKey{}).(*requestPolicy)
	for _, id := range ids {
		p.settings[id] = InitialSettings([]string{uid})
	}
	return ctx
}
func TestLibraryGrantsAreIndependent(t *testing.T) {
	ctx := libraryContext("user", "a", "b")
	a := &types.KnowledgeBase{ID: "a"}
	b := &types.KnowledgeBase{ID: "b"}
	ga, err := ResolveKB(ctx, a, types.KBRead)
	require.NoError(t, err)
	gb, err := ResolveKB(ctx, b, types.KBWrite)
	require.NoError(t, err)
	left, right := ga.Context(ctx), gb.Context(ctx)
	require.False(t, HasKBGrant(left, "b", types.KBRead))
	require.False(t, HasKBGrant(right, "a", types.KBRead))
	require.False(t, HasKBGrant(ga.Context(libraryContext("other", "a")), "a", types.KBRead))
	a.ID = "b"
	require.False(t, HasKBGrant(ga.Context(ctx), "b", types.KBRead))
}
