package service

import (
	"context"
	"errors"
	"strings"

	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

// Sentinel errors so the handler can map cleanly to HTTP status codes
// without leaking GORM internals.
var (
	ErrFavoriteKBUnavailable = errors.New("knowledge base not found")
	ErrFavoriteInvalidType   = errors.New("invalid favorite resource type")
	ErrFavoriteEmptyID       = errors.New("favorite resource id is required")
)

type userResourceFavoriteService struct {
	repo   interfaces.UserResourceFavoriteRepository
	kbRepo interfaces.KnowledgeBaseRepository
}

// NewUserResourceFavoriteService 创建个人收藏服务。添加知识库收藏时检查可见性，
// 失去访问权限后仍可取消收藏。
func NewUserResourceFavoriteService(repo interfaces.UserResourceFavoriteRepository, kbRepo interfaces.KnowledgeBaseRepository) interfaces.UserResourceFavoriteService {
	return &userResourceFavoriteService{repo: repo, kbRepo: kbRepo}
}

func (s *userResourceFavoriteService) List(
	ctx context.Context, userID string, resourceType string,
) ([]*types.UserResourceFavorite, error) {
	if !types.IsValidFavoriteResourceType(resourceType) {
		return nil, ErrFavoriteInvalidType
	}
	return s.repo.List(ctx, userID, resourceType)
}

func (s *userResourceFavoriteService) Add(
	ctx context.Context, userID string, resourceType, resourceID string,
) error {
	if !types.IsValidFavoriteResourceType(resourceType) {
		return ErrFavoriteInvalidType
	}
	if strings.TrimSpace(resourceID) == "" {
		return ErrFavoriteEmptyID
	}
	if resourceType == types.ResourceTypeKB {
		kb, err := s.kbRepo.GetKnowledgeBaseByID(ctx, resourceID)
		if errors.Is(err, repository.ErrKnowledgeBaseNotFound) {
			return ErrFavoriteKBUnavailable
		}
		if err != nil {
			return err
		}
		if kb.IsTemporary {
			return ErrFavoriteKBUnavailable
		}
		// 收藏属于个人偏好，仅要求能看到该库。
		allowed, err := access.CheckPolicy(ctx, kb.ID, policy.KBView)
		if err != nil {
			return err
		}
		if !allowed {
			return ErrFavoriteKBUnavailable
		}
	}
	_, err := s.repo.Add(ctx, userID, resourceType, resourceID)
	return err
}

func (s *userResourceFavoriteService) Remove(
	ctx context.Context, userID string, resourceType, resourceID string,
) error {
	if !types.IsValidFavoriteResourceType(resourceType) {
		return ErrFavoriteInvalidType
	}
	if strings.TrimSpace(resourceID) == "" {
		return ErrFavoriteEmptyID
	}
	_, err := s.repo.Remove(ctx, userID, resourceType, resourceID)
	return err
}
