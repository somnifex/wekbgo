package access

import (
	"context"
	"testing"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestResolveKBPermissionMatrix(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	initAccessTestSchema(t, db)
	require.NoError(t, db.Exec(`INSERT INTO kb_permissions(kb_id,revision,visibility,published) VALUES ('a',1,'restricted',false),('b',1,'restricted',false)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO kb_owners(kb_id,user_id) VALUES ('a','owner'),('b','owner')`).Error)

	ctx := context.WithValue(context.Background(), types.UserIDContextKey, "owner")
	ctx = types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalWebUser, ID: "owner"})
	ctx = WithPolicy(ctx, PermissionStore{DB: db}, policy.KBView)

	a := &types.KnowledgeBase{ID: "a", CreatorID: "creator"}
	b := &types.KnowledgeBase{ID: "b"}
	for _, uid := range []string{"owner", "creator", "stranger"} {
		user := context.WithValue(ctx, types.UserIDContextKey, uid)
		user = context.WithValue(user, types.SystemAdminContextKey, false)
		user = types.WithPrincipal(user, types.Principal{Type: types.PrincipalWebUser, ID: uid})
		for _, level := range []types.KBPermission{types.KBRead, types.KBWrite, types.KBManage} {
			_, err := ResolveKB(user, a, level)
			require.Equal(t, uid == "owner", err == nil)
		}
	}
	// System admin (web session) has full KB access automatically.
	adminCtx := context.WithValue(ctx, types.UserIDContextKey, "stranger")
	adminCtx = context.WithValue(adminCtx, types.SystemAdminContextKey, true)
	adminCtx = types.WithPrincipalAuthSource(adminCtx, types.AuthSourceWeb)
	adminCtx = types.WithPrincipal(adminCtx, types.Principal{Type: types.PrincipalWebUser, ID: "stranger"})
	for _, level := range []types.KBPermission{types.KBRead, types.KBWrite, types.KBManage} {
		_, err := ResolveKB(adminCtx, a, level)
		require.NoError(t, err)
	}

	_, err = ResolveKB(ctx, nil, types.KBRead)
	require.ErrorIs(t, err, ErrNotFound)
	_, err = ResolveKB(context.Background(), a, types.KBRead)
	require.ErrorIs(t, err, ErrForbidden)
	require.NoError(t, AuthorizeKBAccess(ctx, []*types.KnowledgeBase{a, b}))
	setTestOwnerSnapshot(ctx, "b", "other")
	require.Error(t, AuthorizeKBAccess(ctx, []*types.KnowledgeBase{a, b}))
	key := types.WithAPIKeyScope(ctx, types.APIKeyScope{KeyID: 1})
	_, err = ResolveKB(key, a, types.KBRead)
	require.Error(t, err)
}
