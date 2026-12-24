package types

import "context"

// Caller keeps the authenticated subject stable across service and worker calls.
type Caller struct {
	UserID    string
	Principal Principal
	KeyID     uint64
}

func WithCaller(ctx context.Context, caller Caller) context.Context {
	return context.WithValue(ctx, CallerContextKey, caller)
}
func CallerFromContext(ctx context.Context) Caller {
	if caller, ok := ctx.Value(CallerContextKey).(Caller); ok {
		return caller
	}
	uid, _ := UserIDFromContext(ctx)
	principal, _ := PrincipalFromContext(ctx)
	scope, _ := APIKeyScopeFromContext(ctx)
	return Caller{UserID: uid, Principal: principal, KeyID: scope.KeyID}
}

// KBPermission describes how an already authorized operation uses its resources.
type KBPermission uint8

const (
	KBRead KBPermission = iota + 1
	KBWrite
	KBManage
)

func (p KBPermission) IsValid() bool { return p >= KBRead && p <= KBManage }
func (p KBPermission) HasPermission(required KBPermission) bool {
	return p.IsValid() && required.IsValid() && p >= required
}
