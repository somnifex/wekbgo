package service

import (
	"context"

	"github.com/somnifex/wekbgo/internal/application/access"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
)

func kbReadPermissions(ctx context.Context) *access.KBPermissions {
	return access.NewKBPermissions(ctx)
}
func requireKBRead(ctx context.Context, kb *types.KnowledgeBase) error {
	if kb != nil {
		allowed, err := kbReadPermissions(ctx).Check(kb.ID, types.KBRead)
		if err != nil {
			return err
		}
		if allowed {
			return nil
		}
	}
	return apperrors.NewForbiddenError("无权访问该知识库")
}
func requireKBWrite(ctx context.Context, kb *types.KnowledgeBase) (context.Context, error) {
	if err := access.RequireKBWrite(ctx, kb); err != nil {
		return ctx, apperrors.NewForbiddenError("无权修改该知识库")
	}
	return ctx, nil
}

func (s *knowledgeService) writableFAQKnowledgeBase(
	ctx context.Context,
	kbID string,
) (*types.KnowledgeBase, context.Context, error) {
	kb, err := s.validateFAQKnowledgeBase(ctx, kbID)
	if err != nil {
		return nil, ctx, err
	}
	ctx, err = requireKBWrite(ctx, kb)
	return kb, ctx, err
}
