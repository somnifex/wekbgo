package service

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
)

func (s *iamService) MyAccessSummary(ctx context.Context) (*interfaces.MyAccessSummary, error) {
	page, err := s.myAccess(ctx, interfaces.MyKBFilter{})
	if err != nil {
		return nil, err
	}
	return &page.MyAccessSummary, nil
}

func (s *iamService) ListMyKBPermissions(ctx context.Context, filter interfaces.MyKBFilter) (*interfaces.MyKBPage, error) {
	roleConflict := filter.RoleID != "" && filter.Source != "" && filter.Source != "role" && filter.Source != "assigned"
	if filter.Page < 1 || filter.PageSize < 1 || filter.PageSize > 100 || roleConflict {
		return nil, apperrors.NewBadRequestError("invalid permission filters")
	}
	filter.Keyword = strings.ToLower(strings.TrimSpace(filter.Keyword))
	return s.myAccess(ctx, filter)
}

func myRoleStatus(role interfaces.MyRole, now time.Time) string {
	switch {
	case role.Status != string(types.RoleStatusActive):
		return "disabled"
	case role.ExpiresAt != nil && !now.Before(*role.ExpiresAt):
		return "expired"
	case role.StartsAt != nil && now.Before(*role.StartsAt):
		return "pending"
	default:
		return "active"
	}
}

func (s *iamService) myAccess(ctx context.Context, f interfaces.MyKBFilter) (*interfaces.MyKBPage, error) {
	reader, err := access.NewMyAccessReader(ctx)
	if err != nil {
		return nil, apperrors.NewForbiddenError("web session required")
	}
	page := &interfaces.MyKBPage{Page: f.Page, PageSize: f.PageSize, Items: []interfaces.MyKBAccess{}, AllActions: policy.AllKBActions()}
	page.IsSystemAdmin = types.IsSystemAdminFromContext(ctx)
	page.Stats = map[string]int{"total": 0, "read": 0, "write": 0, "manage": 0, "full": 0, "custom": 0}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		page.EvaluatedAt = time.Now().UTC()
		page.Roles = []interfaces.MyRole{}
		if err := tx.Table("user_roles ur").Select(`ur.role_id,ur.starts_at,ur.expires_at,r.code AS role_code,
 r.name AS role_name,r.kind AS role_kind,r.status`).
			Joins("JOIN roles r ON r.id=ur.role_id AND r.deleted_at IS NULL").
			Where("ur.user_id=? AND ur.revoked_at IS NULL", types.CallerFromContext(ctx).UserID).
			Order("r.code,r.id").Find(&page.Roles).Error; err != nil {
			return err
		}
		roleIndex := make(map[string]int, len(page.Roles))
		for i, r := range page.Roles {
			page.Roles[i].Status = myRoleStatus(r, page.EvaluatedAt)
			roleIndex[r.RoleID] = i
		}
		return reader.Visit(ctx, tx, page.EvaluatedAt, func(kb interfaces.MyKBAccess) {
			// 某个角色即使只贡献编辑等单项权限，也应在最终可见的库中计数。
			page.Stats["total"]++
			page.Stats[kb.Level]++
			for _, src := range kb.Sources {
				if i, ok := roleIndex[src.RoleID]; src.Type == "role" && ok {
					page.Roles[i].KnowledgeBaseCount++
				}
			}
			if f.PageSize == 0 || !matchesMyKB(kb, f) {
				return
			}
			if page.Total/f.PageSize == f.Page-1 {
				slices.SortFunc(kb.Sources, func(a, b interfaces.MyKBSource) int {
					if a.Type != b.Type {
						return strings.Compare(a.Type, b.Type)
					}
					return cmp.Compare(roleIndex[a.RoleID], roleIndex[b.RoleID])
				})
				page.Items = append(page.Items, kb)
			}
			page.Total++
		})
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	return page, nil
}

func matchesMyKB(kb interfaces.MyKBAccess, f interfaces.MyKBFilter) bool {
	if f.Level != "" && kb.Level != f.Level {
		return false
	}
	if f.Keyword != "" && !strings.Contains(strings.ToLower(kb.Name), f.Keyword) {
		return false
	}
	return slices.ContainsFunc(kb.Sources, func(src interfaces.MyKBSource) bool {
		if f.RoleID != "" && src.RoleID != f.RoleID {
			return false
		}
		if f.Source == "assigned" {
			return src.Type == "role" || src.Type == "direct" || src.Type == "owner"
		}
		return f.Source == "" || src.Type == f.Source
	})
}
