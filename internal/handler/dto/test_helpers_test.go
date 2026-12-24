package dto

import (
	"context"

	"github.com/somnifex/wekbgo/internal/types"
)

func adminContext() context.Context {
	ctx := context.Background()
	return context.WithValue(ctx, types.SystemAdminContextKey, true)
}

func viewerContext() context.Context {
	ctx := context.Background()
	return context.WithValue(ctx, types.SystemAdminContextKey, false)
}

func ownerContext() context.Context {
	ctx := context.Background()
	return context.WithValue(ctx, types.SystemAdminContextKey, true)
}
