package access

import (
	"context"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
)

func AuthorizeKBAccess(ctx context.Context, kbs []*types.KnowledgeBase) error {
	for _, kb := range kbs {
		if kb == nil || kb.ID == "" || kb.DeletedAt.Valid {
			return apperrors.NewNotFoundError("knowledge base not found")
		}
		ok, err := CheckPolicy(ctx, kb.ID, policy.SearchExecute)
		if err != nil {
			return err
		}
		if !ok {
			return apperrors.NewNotFoundError("knowledge base not found")
		}
	}
	return nil
}
