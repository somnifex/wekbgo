package middleware

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/types"
)

type authSession struct {
	// User is the authenticated (possibly synthetic) user. Required.
	User        *types.User
	Principal   types.Principal
	SystemAdmin bool
	// APIKeyScope marks machine principals; the APIKeyGate authorizes them
	// per-route from this scope.
	APIKeyScope *types.APIKeyScope
	// Extra carries surface-specific context values (e.g. the authenticated
	// embed channel) that must be visible on both surfaces like the rest.
	Extra map[types.ContextKey]any
	// AuthSource is how Principal was verified (types.AuthSource*). Required
	// for every principal-bearing session.
	AuthSource string
}

// applyAuthSession writes the session onto BOTH context surfaces of the
// gin request:
//
//   - c.Keys (read via c.Get / helpers that take *gin.Context)
//   - c.Request.Context() (read via types.*FromContext)
//
// Every auth middleware must go through this helper instead of hand-writing
// the pairs; a key set on only one surface is a latent bug that surfaces as
// "works in handler A, broken in handler B" depending on which read style
// the handler uses.
func applyAuthSession(c *gin.Context, s authSession) {
	ctx := c.Request.Context()
	set := func(key types.ContextKey, v any) {
		c.Set(key.String(), v)
		ctx = context.WithValue(ctx, key, v)
	}

	if s.User != nil {
		set(types.UserContextKey, s.User)
		set(types.UserIDContextKey, s.User.ID)
	}
	c.Set(types.PrincipalContextKey.String(), s.Principal)
	ctx = types.WithPrincipal(ctx, s.Principal)
	if s.AuthSource != "" {
		set(types.PrincipalAuthSourceContextKey, s.AuthSource)
	}
	set(types.SystemAdminContextKey, s.SystemAdmin)
	if s.APIKeyScope != nil {
		ctx = types.WithAPIKeyScope(ctx, *s.APIKeyScope)
	}
	for key, v := range s.Extra {
		set(key, v)
	}

	ctx = types.WithCaller(ctx, types.CallerFromContext(ctx))
	c.Request = c.Request.WithContext(ctx)
}
