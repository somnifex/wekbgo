package access

import (
	"context"
	"testing"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func initAccessTestSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users(id text primary key, username text, is_active boolean, is_system_admin boolean DEFAULT false, deleted_at datetime)`,
		`CREATE TABLE IF NOT EXISTS knowledge_bases(id text primary key, deleted_at datetime)`,
		`CREATE TABLE IF NOT EXISTS kb_permissions(kb_id text primary key, revision int, visibility text DEFAULT 'restricted', published boolean DEFAULT false, updated_at datetime)`,
		`CREATE TABLE IF NOT EXISTS kb_owners(kb_id text, user_id text, granted_by text, created_at datetime, PRIMARY KEY(kb_id, user_id))`,
		`CREATE TABLE IF NOT EXISTS roles(id text primary key, code text, name text, description text, kind text, status text DEFAULT 'active', assignable_to_key boolean DEFAULT false, revision int DEFAULT 1, created_by text, created_at datetime, updated_at datetime, deleted_at datetime)`,
		`CREATE TABLE IF NOT EXISTS role_permissions(role_id text, action text, allowed boolean DEFAULT true, delegable boolean DEFAULT false, created_at datetime, PRIMARY KEY(role_id, action))`,
		`CREATE TABLE IF NOT EXISTS user_roles(id text primary key, user_id text, role_id text, starts_at datetime, expires_at datetime, granted_by text, revoked_at datetime, revoked_by text, revision int DEFAULT 1, created_at datetime)`,
		`CREATE TABLE IF NOT EXISTS service_accounts(id text primary key, name text, description text, status text DEFAULT 'active', revision int DEFAULT 1, created_by text, created_at datetime, updated_at datetime, deleted_at datetime)`,
		`CREATE TABLE IF NOT EXISTS service_account_roles(id text primary key, service_account_id text, role_id text, granted_by text, revoked_at datetime, revoked_by text, created_at datetime)`,
		`CREATE TABLE IF NOT EXISTS kb_role_grants(id text primary key, kb_id text, role_id text, mode text, permissions text, starts_at datetime, expires_at datetime, granted_by text, revision int DEFAULT 1, created_at datetime, updated_at datetime)`,
		`CREATE TABLE IF NOT EXISTS kb_user_grants(id text primary key, kb_id text, user_id text, permissions text, reason text, starts_at datetime, expires_at datetime, granted_by text, revision int DEFAULT 1, created_at datetime, updated_at datetime)`,
		`CREATE TABLE IF NOT EXISTS api_key_roles(id text primary key, api_key_id int, user_role_id text, service_account_role_id text, created_at datetime)`,
		`CREATE TABLE IF NOT EXISTS mcp_endpoint_roles(endpoint_id text, user_role_id text, created_at datetime, PRIMARY KEY(endpoint_id, user_role_id))`,
	}
	for _, s := range stmts {
		require.NoError(t, db.Exec(s).Error)
	}
}

func setTestOwnerSnapshot(ctx context.Context, kbID, ownerID string) {
	p := ctx.Value(policyKey{}).(*requestPolicy)
	meta := KBPolicyMeta{KBID: kbID, Revision: 1, Visibility: "restricted"}
	p.metas[kbID] = meta
	key := snapshotCacheKey(ctx, kbID)
	caller := types.CallerFromContext(ctx)
	snap := kbSnapshot{meta: meta, hasAnyOwner: ownerID != ""}
	if caller.UserID != "" && caller.UserID == ownerID {
		snap.isOwner = true
		snap.grants = []policy.Grant{{
			Source:       policy.KnowledgeOwner,
			SourceID:     "kb_owner:" + kbID,
			Subject:      policy.Subject{Kind: policy.User, ID: ownerID},
			ResourceKind: policy.KnowledgeBase,
			Scope:        policy.Scope{Mode: policy.Selected, IDs: []string{kbID}},
			Actions:      policy.AllKBActions(),
			Active:       true,
		}}
	}
	p.snapshots[key] = snap
}

func libraryContext(uid string, ids ...string) context.Context {
	ctx := context.WithValue(context.Background(), types.UserIDContextKey, uid)
	ctx = types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalWebUser, ID: uid})
	ctx = WithPolicy(ctx, PermissionStore{DB: &gorm.DB{}}, policy.KBView)
	for _, id := range ids {
		setTestOwnerSnapshot(ctx, id, uid)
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
