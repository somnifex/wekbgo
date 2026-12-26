package service

import (
	"testing"

	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

func TestIAMRoleChangesTakeEffectOnNextRequest(t *testing.T) {
	db := setupUnifiedIAMTestDB(t)
	svc := NewIAMService(db, nil)
	admin := webUserCtx("admin", true)
	check := func(user, kb string, action policy.Action, want bool) {
		t.Helper()
		ctx := access.WithPolicy(webUserCtx(user, false), access.PermissionStore{DB: db}, action)
		ok, err := access.CheckPolicy(ctx, kb, action)
		require.NoError(t, err)
		require.Equal(t, want, ok, "%s %s %s", user, kb, action)
	}
	create := func(name, user string, perms []interfaces.RolePermissionInput) *interfaces.RoleDetail {
		t.Helper()
		role, err := svc.CreateRole(admin, interfaces.CreateRoleRequest{Code: name, Name: name, Kind: types.RoleKindBusiness, Permissions: perms})
		require.NoError(t, err)
		_, err = svc.GrantUserRole(admin, user, interfaces.GrantUserRoleRequest{RoleID: role.ID})
		require.NoError(t, err)
		check(user, "kb-1", policy.KBView, false)
		_, err = svc.UpsertKBRoleGrant(admin, "kb-1", interfaces.UpsertKBRoleGrantRequest{RoleID: role.ID, Mode: types.GrantModeInherit})
		require.NoError(t, err)
		check(user, "kb-1", policy.KBView, true)
		check(user, "kb-2", policy.KBView, false)
		return role
	}
	read := []interfaces.RolePermissionInput{{Action: string(policy.KBView), Allowed: true}, {Action: string(policy.ContentView), Allowed: true}}
	write := append(read, interfaces.RolePermissionInput{Action: string(policy.ContentEdit), Allowed: true})
	reader := create("reader", "alice", read)
	writer := create("writer", "bob", write)
	check("alice", "kb-1", policy.ContentView, true)
	check("alice", "kb-1", policy.ContentEdit, false)
	check("bob", "kb-1", policy.ContentEdit, true)
	check("bob", "kb-1", policy.ContentDelete, false)
	impact, err := svc.PreviewRoleImpact(admin, reader.ID)
	require.NoError(t, err)
	require.EqualValues(t, 1, impact.AffectedUsers)
	require.EqualValues(t, 1, impact.AffectedKnowledgeBases)

	hybrid := types.RoleKindHybrid
	updated, err := svc.UpdateRole(admin, reader.ID, interfaces.UpdateRoleRequest{
		Revision: reader.Revision, Kind: &hybrid,
		Permissions: append(write, interfaces.RolePermissionInput{Action: string(policy.IAMRoleRead), Allowed: true}, interfaces.RolePermissionInput{Action: string(policy.ContentDelete), Delegable: true}),
		Scopes:      []interfaces.RoleScopeInput{{ResourceType: "role", ResourceID: writer.ID}},
	})
	require.NoError(t, err)
	check("alice", "kb-1", policy.ContentEdit, true)
	check("alice", "kb-1", policy.ContentDelete, false)
	alice := webUserCtx("alice", false)
	actor, err := access.ResolveIAMActor(alice, db)
	require.NoError(t, err)
	require.True(t, actor.CanDelegate(policy.ContentDelete))
	_, err = svc.GetRole(alice, writer.ID)
	require.NoError(t, err)
	_, err = svc.GetRole(alice, reader.ID)
	require.Error(t, err)
	_, err = svc.UpdateRole(admin, reader.ID, interfaces.UpdateRoleRequest{Revision: reader.Revision, Permissions: read})
	require.ErrorContains(t, err, "revision conflict")
	check("alice", "kb-1", policy.ContentEdit, true)
	business := types.RoleKindBusiness
	_, err = svc.UpdateRole(admin, reader.ID, interfaces.UpdateRoleRequest{
		Revision: updated.Revision, Kind: &business, Permissions: read, Scopes: []interfaces.RoleScopeInput{},
	})
	require.NoError(t, err)
	check("alice", "kb-1", policy.ContentEdit, false)
	_, err = svc.GetRole(alice, writer.ID)
	require.Error(t, err)
	_, err = svc.SetRoleStatus(admin, writer.ID, types.RoleStatusDisabled)
	require.NoError(t, err)
	check("bob", "kb-1", policy.ContentEdit, false)
	_, err = svc.SetRoleStatus(admin, writer.ID, types.RoleStatusActive)
	require.NoError(t, err)
	check("bob", "kb-1", policy.ContentEdit, true)
}
