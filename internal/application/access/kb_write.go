package access

import (
	"context"

	"github.com/somnifex/wekbgo/internal/types"
)

// role checks belong to the entry point that resolved the grant; an execution
func RequireKBWrite(ctx context.Context, kb *types.KnowledgeBase) error {
	if kb == nil || kb.ID == "" {
		return ErrNotFound
	}
	if scope, ok := types.APIKeyScopeFromContext(ctx); ok &&
		!scope.HasCapability(types.APIKeyCapabilityIngest) {
		return ErrForbidden
	}
	if !HasKBGrant(ctx, kb.ID, types.KBWrite) {
		return ErrForbidden
	}
	return nil
}

// WithKBTaskWrite is for trusted workers continuing an admitted operation.
// The worker supplies a server-loaded KB and verifies its child-resource
// bindings before any side effects. It grants only this KB, preserves the
// original caller (including an absent caller), and never creates an Admin.
// This is a task execution grant, not a way to authorize an incoming request.
func WithKBTaskWrite(ctx context.Context, kb *types.KnowledgeBase) (context.Context, error) {
	if kb == nil || kb.ID == "" || authenticatedRequest(ctx) {
		return ctx, ErrForbidden
	}
	grant := kbGrant{
		caller: types.CallerFromContext(ctx),
		kbID:   kb.ID,

		permission: types.KBWrite,
		task:       true,
	}
	// A worker gets exactly one scope, without inheriting another task's KBs.
	return context.WithValue(ctx, types.KBGrantsContextKey, []kbGrant{grant}), nil
}
