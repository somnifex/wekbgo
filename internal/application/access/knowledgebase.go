// Package access authorizes server-loaded resources for the original caller.
package access

import (
	"context"
	"errors"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
)

var (
	ErrUnauthorized = errors.New("kb_access: unauthorized")
	ErrNotFound     = errors.New("kb_access: not found")
	ErrForbidden    = errors.New("kb_access: forbidden")
)

type KBAccess struct {
	KnowledgeBase        *types.KnowledgeBase
	Caller               types.Caller
	Permission           types.KBPermission
	authorizedID         string
	authorizedPermission types.KBPermission
	authorizedCaller     types.Caller
}

func (a *KBAccess) Context(ctx context.Context) context.Context { return a.WithGrant(ctx) }
func (a *KBAccess) WithGrant(ctx context.Context) context.Context {
	if a == nil || a.KnowledgeBase == nil || a.authorizedID == "" || a.KnowledgeBase.ID != a.authorizedID || a.Permission != a.authorizedPermission || a.Caller != a.authorizedCaller || a.Caller != types.CallerFromContext(ctx) {
		return ctx
	}
	existing, _ := ctx.Value(types.KBGrantsContextKey).([]kbGrant)
	grants := append(append([]kbGrant(nil), existing...), kbGrant{caller: a.Caller, kbID: a.authorizedID, permission: a.Permission})
	return context.WithValue(ctx, types.KBGrantsContextKey, grants)
}

func ResolveKB(ctx context.Context, kb *types.KnowledgeBase, required types.KBPermission) (*KBAccess, error) {
	if kb == nil || kb.ID == "" || kb.DeletedAt.Valid {
		return nil, ErrNotFound
	}
	if !required.IsValid() || !authenticatedRequest(ctx) {
		return nil, ErrForbidden
	}
	if err := types.AuthorizeAPIKeyKnowledgeBases(ctx, kb.ID); err != nil {
		return nil, err
	}
	action, _ := ctx.Value(actionKey{}).(policy.Action)
	if p, _ := ctx.Value(policyKey{}).(*requestPolicy); action == "" && p != nil {
		action = p.action
	}
	if required == types.KBManage {
		action = policy.KBKeyManage
	}
	if required == types.KBWrite {
		switch action {
		case "", policy.KBView, policy.AssetView, policy.SearchExecute, policy.AssetPreview, policy.AssetDownload, policy.SearchCitationView, policy.TaskView:
			action = policy.ContentEdit
		}
	}
	ok, err := CheckPolicy(ctx, kb.ID, action)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	return &KBAccess{KnowledgeBase: kb, Caller: types.CallerFromContext(ctx), Permission: required, authorizedID: kb.ID, authorizedPermission: required, authorizedCaller: types.CallerFromContext(ctx)}, nil
}
