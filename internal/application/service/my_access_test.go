package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

func TestMyPermissionsMatchKnowledgeBaseView(t *testing.T) {
	db := setupUnifiedIAMTestDB(t)
	svc := NewIAMService(db, nil)
	for _, q := range []string{
		`INSERT INTO roles(id,code,name,kind) VALUES('a','read','同名','business'),('b','write','同名','business'),('c','unused','无库','iam')`,
		`INSERT INTO user_roles(id,user_id,role_id,granted_by) VALUES ('ua','alice','a','private'),('ub','alice','b','private'),('uc','alice','c','private')`,
		`INSERT INTO role_permissions(role_id,action,allowed,delegable) VALUES ('a','kb.view',1,0),('a','content.view',1,0),('a','kb.delete',1,0),('b','content.edit',1,0),('b','member.manage',0,1),('b','kb.owner.transfer',1,0)`,
		`INSERT INTO kb_role_grants(id,kb_id,role_id,mode,permissions) VALUES ('ga','kb-1','a','restricted','["kb.view","content.view"]'),('gb','kb-1','b','inherit',NULL),('gc','kb-2','b','inherit',NULL)`,
		`INSERT INTO kb_user_grants(id,kb_id,user_id,permissions) VALUES ('d','kb-1','alice','["asset.download","content.view"]'),('foreign','kb-2','bob','["kb.view"]')`,
	} {
		require.NoError(t, db.Exec(q).Error)
	}
	end := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	require.NoError(t, db.Exec("UPDATE user_roles SET expires_at=? WHERE id='ub'", end.Add(time.Hour)).Error)
	require.NoError(t, db.Exec("UPDATE kb_role_grants SET expires_at=? WHERE id='gb'", end).Error)
	ctx := access.WithPolicy(webUserCtx("alice", false), access.PermissionStore{DB: db}, policy.KBView)
	f := interfaces.MyKBFilter{Page: 1, PageSize: 20, RoleID: "b", Keyword: "研发", Level: "write"}
	page, err := svc.ListMyKBPermissions(ctx, f)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.Equal(t, 1, page.Total)
	require.Equal(t, 1, page.Stats["total"])
	require.Len(t, page.Roles, 3)
	byID := func(id string) interfaces.MyRole {
		t.Helper()
		for _, role := range page.Roles {
			if role.RoleID == id {
				return role
			}
		}
		t.Fatalf("missing role %s", id)
		return interfaces.MyRole{}
	}
	require.Equal(t, 1, byID("b").KnowledgeBaseCount)
	require.Zero(t, byID("c").KnowledgeBaseCount)
	row := page.Items[0]
	require.Equal(t, "研发知识库", row.Name)
	require.True(t, row.Limited)
	require.Len(t, row.Sources, 3)
	require.ElementsMatch(t, []policy.Action{policy.KBView, policy.ContentView, policy.ContentEdit, policy.AssetDownload}, row.AllowedActions)
	view := access.PermissionView(ctx, &types.KnowledgeBase{ID: row.KBID})
	require.Equal(t, view["allowed_actions"], row.AllowedActions)
	require.Equal(t, "direct", row.Sources[0].Type)
	require.Contains(t, row.Sources[0].Actions, policy.ContentView)
	require.Contains(t, row.Sources[1].Actions, policy.ContentView)
	require.Equal(t, "b", row.Sources[2].RoleID)
	require.Equal(t, []policy.Action{policy.ContentEdit}, row.Sources[2].Actions)
	require.Equal(t, &end, row.Sources[2].ExpiresAt)
	data, err := json.Marshal(page)
	require.NoError(t, err)
	for _, secret := range []string{"user_role:", "kb_user_grant:", "private", "granted_by", "kb-2", "user_id", "source_id", "foreign"} {
		require.NotContains(t, string(data), secret)
	}
	require.NoError(t, db.Exec("UPDATE roles SET status='disabled' WHERE id='b'").Error)
	page, err = svc.ListMyKBPermissions(ctx, f)
	require.NoError(t, err)
	require.Empty(t, page.Items)
	require.Equal(t, 1, page.Stats["read"])
	require.Equal(t, "disabled", byID("b").Status)
	require.NoError(t, db.Exec("UPDATE user_roles SET revoked_at=CURRENT_TIMESTAMP WHERE id='ua'").Error)
	summary, err := svc.MyAccessSummary(ctx)
	require.NoError(t, err)
	require.Zero(t, summary.Stats["total"])
	require.Len(t, summary.Roles, 2)
}

func TestMyPermissionsVisibilityAndWebIdentity(t *testing.T) {
	db := setupUnifiedIAMTestDB(t)
	svc := NewIAMService(db, nil)
	require.NoError(t, db.Exec("UPDATE kb_permissions SET visibility='all_users'").Error)
	allow := false
	web := func(user string, admin bool) context.Context {
		return access.WithPolicy(webUserCtx(user, admin), access.PermissionStore{DB: db, AllowAllUsers: func(context.Context) bool { return allow }}, policy.KBView)
	}
	ctx := web("alice", false)
	f := interfaces.MyKBFilter{Page: 1, PageSize: 1}
	for _, bad := range []context.Context{context.Background(), types.WithAPIKeyScope(ctx, types.APIKeyScope{KeyID: 1}), types.WithPrincipalAuthSource(ctx, types.AuthSourceAPISignedToken), types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalWebUser, ID: "bob"}), types.WithPrincipal(ctx, types.MCPEndpointPrincipal("x"))} {
		_, err := svc.MyAccessSummary(bad)
		require.Error(t, err)
	}
	p, err := svc.ListMyKBPermissions(ctx, f)
	require.NoError(t, err)
	require.Empty(t, p.Items)
	allow = true
	p, err = svc.ListMyKBPermissions(ctx, f)
	require.NoError(t, err)
	require.Equal(t, 2, p.Total)
	require.Len(t, p.Items, 1)
	require.Equal(t, "kb-2", p.Items[0].KBID)
	require.Len(t, p.Items[0].AllowedActions, 5)
	require.True(t, p.Items[0].Limited)
	require.Equal(t, "all_users", p.Items[0].Sources[0].Type)
	f.Page = 2
	p, err = svc.ListMyKBPermissions(ctx, f)
	require.NoError(t, err)
	require.Equal(t, "kb-1", p.Items[0].KBID)
	require.NoError(t, db.Exec("DELETE FROM kb_owners WHERE kb_id='kb-2'").Error)
	f.Page = 1
	p, err = svc.ListMyKBPermissions(ctx, f)
	require.NoError(t, err)
	require.Equal(t, 1, p.Total)
	f.Source = "assigned"
	p, err = svc.ListMyKBPermissions(web("admin", true), f)
	require.NoError(t, err)
	require.Equal(t, 1, p.Total)
	require.Equal(t, 2, p.Stats["full"])
	require.True(t, p.Items[0].IsOwner)
	require.Len(t, p.Items[0].Sources, 3)
	require.Contains(t, p.Items[0].AllowedActions, policy.KBOwnerTransfer)
	require.NoError(t, db.Exec("UPDATE knowledge_bases SET is_temporary=1 WHERE id='kb-1'").Error)
	require.NoError(t, db.Exec("UPDATE knowledge_bases SET deleted_at=CURRENT_TIMESTAMP WHERE id='kb-2'").Error)
	summary, err := svc.MyAccessSummary(web("admin", true))
	require.NoError(t, err)
	require.Zero(t, summary.Stats["total"])
}

func TestMyRoleWindow(t *testing.T) {
	now := time.Now()
	r := interfaces.MyRole{Status: "active", StartsAt: &now}
	require.Equal(t, "active", myRoleStatus(r, now))
	require.Equal(t, "pending", myRoleStatus(r, now.Add(-time.Second)))
	r.StartsAt = nil
	r.ExpiresAt = &now
	require.Equal(t, "expired", myRoleStatus(r, now))
}
