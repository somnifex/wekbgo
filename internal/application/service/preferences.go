package service

import (
	"context"
	"encoding/json"

	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

const (
	ModelDefaultsKey   = "models.defaults"
	RetrievalConfigKey = "search.retrieval"
	ParserConfigKey    = "documents.parser"
)

func readSetting[T any](ctx context.Context, repo interfaces.SystemSettingRepository, key string) *T {
	if repo == nil {
		return new(T)
	}
	row, err := repo.Get(ctx, key)
	if err == nil && row != nil {
		var v T
		err = json.Unmarshal(row.Value, &v)
		if err == nil {
			return &v
		}
	}
	if err != nil {
		logger.Errorf(ctx, "read setting %s: %v", key, err)
	}
	return new(T)
}
func auditActor(ctx context.Context) string { return types.CallerFromContext(ctx).UserID }
func auditActorRole(ctx context.Context) string {
	p, _ := types.PrincipalFromContext(ctx)
	return p.Type
}
