package access

import (
	"context"
	"encoding/json"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"strings"
)

func AssociationUser(ctx context.Context) bool {
	actor := types.CallerFromContext(ctx)
	return actor.UserID != "" && actor.KeyID == 0 && types.PrincipalAuthSourceFromContext(ctx) == types.AuthSourceWeb
}
func AllowAssociation(ctx context.Context, kb string, actions ...policy.Action) bool {
	if !AssociationUser(ctx) {
		return false
	}
	for _, a := range actions {
		if ok, err := CheckPolicy(ctx, kb, a); err != nil || !ok {
			return false
		}
	}
	return true
}
func AssociationAllowed(ctx context.Context, run types.AssociationRun, write bool) bool {
	actions := []policy.Action{policy.KBView, policy.TaskView}
	if write {
		actions = append(actions, policy.IndexRebuild)
	}
	if run.Has("wiki") {
		actions = append(actions, policy.ContentView)
		if run.Mode == "index" {
			actions = append(actions, policy.SearchExecute)
		} else if write {
			actions = append(actions, policy.ContentEdit)
		}
	}
	if run.Has("graph") {
		actions = append(actions, policy.SearchExecute, policy.GraphEntityManage)
	}
	return AllowAssociation(ctx, run.KB, actions...)
}

// The payload digest excludes counters, leases and other mutable run fields.
func AssociationScope(r types.AssociationRun) (TaskScope, []byte) {
	payload, _ := json.Marshal(struct {
		ID, KB, Creator, Mode, Targets, Config, RequestHash, ParentID string
		Snapshot                                                      int64
	}{r.ID, r.KB, r.Creator, r.Mode, r.Targets, r.Config, r.RequestHash, r.ParentID, r.Snapshot})
	return TaskScope{ID: r.ID, Kind: types.TypeAssociationBuild, SourceID: r.KB}, payload
}
func (row TaskScope) checkAssociation(ctx context.Context, payload []byte) error {
	var r struct{ ID, KB, Creator, Mode, Targets string }
	if json.Unmarshal(payload, &r) != nil || row.UserID == "" || row.KeyID != 0 || r.ID != row.ID || r.KB != row.SourceID || r.Creator != row.UserID {
		return ErrForbidden
	}
	req := types.AssociationRequest{Mode: r.Mode, Targets: strings.Split(r.Targets, ","), Key: row.ID}
	if req.Normalize() != nil || !AssociationAllowed(ctx, types.AssociationRun{KB: r.KB, Mode: r.Mode, Targets: r.Targets}, true) {
		return ErrForbidden
	}
	return nil
}
