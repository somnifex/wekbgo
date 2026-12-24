package access

import (
	"context"
	"testing"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestAuthenticatedRequestNeedsPermissionContext(t *testing.T) {
	kb := &types.KnowledgeBase{ID: "kb", TenantID: 9, CreatorID: "creator"}
	base := types.WithCaller(context.Background(), types.Caller{TenantID: 9, UserID: "creator", Role: types.TenantRoleOwner})
	web := types.WithPrincipal(base, types.Principal{Type: types.PrincipalWebUser, ID: "creator"})
	for name, ctx := range map[string]context.Context{
		"用户":    web,
		"租户密钥":  types.WithPrincipalAuthSource(base, types.AuthSourceAPITenantKey),
		"MCP":   types.WithPrincipalAuthSource(base, types.AuthSourceMCPEndpoint),
		"缺少数据库": WithPolicy(web, PermissionStore{}, policy.ContentEdit),
	} {
		t.Run(name, func(t *testing.T) {
			allowed, err := CheckPolicy(ctx, kb.ID, kb.TenantID, policy.SpaceView, "")
			require.ErrorIs(t, err, ErrForbidden)
			require.False(t, allowed)
			require.ErrorIs(t, PrimePolicies(ctx, []*types.KnowledgeBase{kb}), ErrForbidden)
			owner, err := MutationOwner(ctx, kb)
			require.ErrorIs(t, err, ErrForbidden)
			require.Empty(t, owner)
			k := &types.Knowledge{Type: "manual", KnowledgeBaseID: kb.ID, TenantID: kb.TenantID, FilePath: "private", Metadata: types.JSON(`{"content":"secret","status":"draft"}`)}
			out := KnowledgeResponse(ctx, k)
			require.Empty(t, out.FilePath)
			require.JSONEq(t, `{"status":"draft"}`, string(out.Metadata))
			require.Equal(t, "private", k.FilePath)
		})
	}
}
