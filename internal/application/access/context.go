package access

import (
	"context"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
)

type kbGrant struct {
	caller     types.Caller
	kbID       string
	permission types.KBPermission
	task       bool
}

func HasKBGrant(ctx context.Context, kbID string, required types.KBPermission) bool {
	if kbID == "" || !required.IsValid() || types.AuthorizeAPIKeyKnowledgeBases(ctx, kbID) != nil {
		return false
	}
	caller := types.CallerFromContext(ctx)
	grants, _ := ctx.Value(types.KBGrantsContextKey).([]kbGrant)
	for _, g := range grants {
		if g.caller == caller && g.kbID == kbID && g.permission.HasPermission(required) {
			return true
		}
	}
	return false
}
func taskAllows(ctx context.Context, kbID string, action policy.Action) bool {
	if kbID == "" || authenticatedRequest(ctx) {
		return false
	}
	grants, _ := ctx.Value(types.KBGrantsContextKey).([]kbGrant)
	for _, g := range grants {
		if !g.task || g.kbID != kbID || g.caller != types.CallerFromContext(ctx) {
			continue
		}
		switch action {
		case "", policy.KBView, policy.AssetView:
			return true
		case policy.ContentEdit, policy.IndexRebuild, policy.AssetConvert, policy.AssetMetadata, policy.AssetUpload:
			return g.permission.HasPermission(types.KBWrite)
		}
	}
	return false
}

type KBPermissions struct{ ctx context.Context }

func NewKBPermissions(ctx context.Context) *KBPermissions { return &KBPermissions{ctx: ctx} }
func (p *KBPermissions) Check(id string, required types.KBPermission) (bool, error) {
	if id == "" || !required.IsValid() {
		return false, nil
	}
	if err := types.AuthorizeAPIKeyKnowledgeBases(p.ctx, id); err != nil {
		return false, err
	}
	var action policy.Action
	switch required {
	case types.KBWrite:
		action = policy.ContentEdit
	case types.KBManage:
		action = policy.KBKeyManage
	}
	return CheckPolicy(p.ctx, id, action)
}
