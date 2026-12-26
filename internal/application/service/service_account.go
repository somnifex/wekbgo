package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type serviceAccountService struct {
	db       *gorm.DB
	auditSvc interfaces.AuditLogService
}

func NewServiceAccountService(db *gorm.DB, auditSvc interfaces.AuditLogService) interfaces.ServiceAccountService {
	return &serviceAccountService{db: db, auditSvc: auditSvc}
}

func requireTrustedWebSystemAdmin(ctx context.Context) (string, error) {
	if _, isKey := types.APIKeyScopeFromContext(ctx); isKey {
		return "", apperrors.NewForbiddenError("service accounts can only be managed by a web system administrator")
	}
	caller := types.CallerFromContext(ctx)
	if caller.UserID == "" || !types.IsSystemAdminFromContext(ctx) || types.PrincipalAuthSourceFromContext(ctx) != types.AuthSourceWeb {
		return "", apperrors.NewForbiddenError("system administrator privileges required")
	}
	return caller.UserID, nil
}

func (s *serviceAccountService) emitAudit(ctx context.Context, actorID string, action types.AuditAction, targetID string, details any) {
	if s.auditSvc == nil {
		return
	}
	raw, _ := json.Marshal(details)
	_ = s.auditSvc.Log(ctx, &types.AuditLog{
		ActorUserID: actorID,
		ActorRole:   "system_admin",
		Action:      action,
		ScopeType:   "system",
		ScopeID:     targetID,
		TargetType:  "service_account",
		TargetID:    targetID,
		Outcome:     types.AuditOutcomeSuccess,
		Details:     types.JSON(raw),
	})
}

func (s *serviceAccountService) hydrate(ctx context.Context, sa types.ServiceAccount) (*interfaces.ServiceAccountDetail, error) {
	var roles []interfaces.ServiceAccountRoleView
	err := s.db.WithContext(ctx).Raw(`
		SELECT sar.id, sar.service_account_id, sar.role_id, sar.granted_by, sar.revoked_at, sar.revoked_by, sar.created_at,
		       r.code AS role_code, r.name AS role_name, r.kind AS role_kind, r.status AS role_status, r.assignable_to_key AS assignable_to_key
		FROM service_account_roles sar
		JOIN roles r ON r.id = sar.role_id AND r.deleted_at IS NULL
		WHERE sar.service_account_id = ? AND sar.revoked_at IS NULL
		ORDER BY sar.created_at DESC
	`, sa.ID).Scan(&roles).Error
	if err != nil {
		return nil, err
	}
	var keyCount int64
	_ = s.db.WithContext(ctx).Model(&types.APIKey{}).
		Where("holder_type = ? AND holder_id = ? AND revoked_at IS NULL", types.HolderTypeServiceAccount, sa.ID).
		Count(&keyCount).Error
	return &interfaces.ServiceAccountDetail{
		ServiceAccount: sa,
		Roles:          roles,
		KeyCount:       keyCount,
	}, nil
}

func (s *serviceAccountService) List(ctx context.Context) ([]interfaces.ServiceAccountDetail, error) {
	if _, err := requireTrustedWebSystemAdmin(ctx); err != nil {
		return nil, err
	}
	var accounts []types.ServiceAccount
	if err := s.db.WithContext(ctx).Order("created_at DESC").Find(&accounts).Error; err != nil {
		return nil, err
	}
	out := make([]interfaces.ServiceAccountDetail, 0, len(accounts))
	for _, sa := range accounts {
		detail, err := s.hydrate(ctx, sa)
		if err != nil {
			return nil, err
		}
		out = append(out, *detail)
	}
	return out, nil
}

func (s *serviceAccountService) Get(ctx context.Context, id string) (*interfaces.ServiceAccountDetail, error) {
	if _, err := requireTrustedWebSystemAdmin(ctx); err != nil {
		return nil, err
	}
	var sa types.ServiceAccount
	if err := s.db.WithContext(ctx).Where("id = ?", strings.TrimSpace(id)).First(&sa).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("service account not found")
		}
		return nil, err
	}
	return s.hydrate(ctx, sa)
}

func (s *serviceAccountService) Create(ctx context.Context, req interfaces.CreateServiceAccountRequest) (*interfaces.ServiceAccountDetail, error) {
	actorID, err := requireTrustedWebSystemAdmin(ctx)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, apperrors.NewBadRequestError("service account name is required")
	}
	sa := types.ServiceAccount{
		ID:          uuid.NewString(),
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		Status:      types.ServiceAccountStatusActive,
		Revision:    1,
		CreatedBy:   actorID,
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var exists int64
		if err := tx.Model(&types.ServiceAccount{}).Where("LOWER(name) = LOWER(?)", name).Count(&exists).Error; err != nil {
			return err
		}
		if exists > 0 {
			return apperrors.NewConflictError("service account name already exists")
		}
		return tx.Create(&sa).Error
	})
	if err != nil {
		return nil, err
	}
	s.emitAudit(ctx, actorID, types.AuditActionServiceAccountCreated, sa.ID, map[string]any{"name": sa.Name})
	return s.hydrate(ctx, sa)
}

func (s *serviceAccountService) Update(ctx context.Context, id string, req interfaces.UpdateServiceAccountRequest) (*interfaces.ServiceAccountDetail, error) {
	actorID, err := requireTrustedWebSystemAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id = strings.TrimSpace(id)
	var sa types.ServiceAccount
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&sa).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperrors.NewNotFoundError("service account not found")
			}
			return err
		}
		if req.Name != nil {
			name := strings.TrimSpace(*req.Name)
			if name == "" {
				return apperrors.NewBadRequestError("service account name cannot be empty")
			}
			sa.Name = name
		}
		if req.Description != nil {
			sa.Description = strings.TrimSpace(*req.Description)
		}
		if req.Status != nil {
			if *req.Status != types.ServiceAccountStatusActive && *req.Status != types.ServiceAccountStatusDisabled {
				return apperrors.NewBadRequestError("invalid service account status")
			}
			sa.Status = *req.Status
		}
		sa.Revision++
		return tx.Model(&sa).Updates(map[string]any{
			"name":        sa.Name,
			"description": sa.Description,
			"status":      sa.Status,
			"revision":    sa.Revision,
			"updated_at":  time.Now().UTC(),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	s.emitAudit(ctx, actorID, types.AuditActionServiceAccountUpdated, sa.ID, map[string]any{"name": sa.Name, "status": sa.Status})
	return s.hydrate(ctx, sa)
}

func (s *serviceAccountService) Delete(ctx context.Context, id string) error {
	actorID, err := requireTrustedWebSystemAdmin(ctx)
	if err != nil {
		return err
	}
	id = strings.TrimSpace(id)
	now := time.Now().UTC()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var sa types.ServiceAccount
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&sa).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperrors.NewNotFoundError("service account not found")
			}
			return err
		}
		if err := tx.Exec(`DELETE FROM api_key_roles WHERE service_account_role_id IN (SELECT id FROM service_account_roles WHERE service_account_id = ?)`, id).Error; err != nil {
			return err
		}
		if err := tx.Model(&types.ServiceAccountRole{}).
			Where("service_account_id = ? AND revoked_at IS NULL", id).
			Updates(map[string]any{"revoked_at": &now, "revoked_by": actorID}).Error; err != nil {
			return err
		}
		if err := tx.Model(&types.APIKey{}).
			Where("holder_type = ? AND holder_id = ? AND revoked_at IS NULL", types.HolderTypeServiceAccount, id).
			Updates(map[string]any{"revoked_at": &now, "authorization_status": types.CredentialRevoked, "updated_at": now}).Error; err != nil {
			return err
		}
		return tx.Delete(&sa).Error
	})
	if err != nil {
		return err
	}
	s.emitAudit(ctx, actorID, types.AuditActionServiceAccountDeleted, id, map[string]any{"service_account_id": id})
	return nil
}

func (s *serviceAccountService) GrantRole(ctx context.Context, saID string, roleID string) (*interfaces.ServiceAccountRoleView, error) {
	actorID, err := requireTrustedWebSystemAdmin(ctx)
	if err != nil {
		return nil, err
	}
	saID = strings.TrimSpace(saID)
	roleID = strings.TrimSpace(roleID)
	var sa types.ServiceAccount
	if err := s.db.WithContext(ctx).Where("id = ?", saID).First(&sa).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("service account not found")
		}
		return nil, err
	}
	var role types.Role
	if err := s.db.WithContext(ctx).Where("id = ? AND status = ?", roleID, types.RoleStatusActive).First(&role).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("active role not found")
		}
		return nil, err
	}
	if role.Kind != types.RoleKindIAM && role.Kind != types.RoleKindHybrid {
		return nil, apperrors.NewBadRequestError("service accounts can only be bound to iam or hybrid roles")
	}
	sar := types.ServiceAccountRole{
		ID:               uuid.NewString(),
		ServiceAccountID: saID,
		RoleID:           roleID,
		GrantedBy:        actorID,
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var activeCnt int64
		if err := tx.Model(&types.ServiceAccountRole{}).Where("service_account_id = ? AND role_id = ? AND revoked_at IS NULL", saID, roleID).Count(&activeCnt).Error; err != nil {
			return err
		}
		if activeCnt > 0 {
			return apperrors.NewConflictError("service account already has this role assigned")
		}
		return tx.Create(&sar).Error
	})
	if err != nil {
		return nil, err
	}
	s.emitAudit(ctx, actorID, types.AuditActionServiceAccountRoleSet, saID, map[string]any{"action": "grant", "role_id": roleID})
	return &interfaces.ServiceAccountRoleView{
		ServiceAccountRole: sar,
		RoleCode:           role.Code,
		RoleName:           role.Name,
		RoleKind:           role.Kind,
		RoleStatus:         role.Status,
		AssignableToKey:    role.AssignableToKey,
	}, nil
}

func (s *serviceAccountService) RevokeRole(ctx context.Context, saID string, saRoleID string) error {
	actorID, err := requireTrustedWebSystemAdmin(ctx)
	if err != nil {
		return err
	}
	saID = strings.TrimSpace(saID)
	saRoleID = strings.TrimSpace(saRoleID)
	now := time.Now().UTC()
	var sar types.ServiceAccountRole
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND service_account_id = ? AND revoked_at IS NULL", saRoleID, saID).
			First(&sar).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperrors.NewNotFoundError("active service account role assignment not found")
			}
			return err
		}
		if err := detachCredentialRoles(tx, nil, []string{sar.ID}); err != nil {
			return err
		}
		return tx.Model(&sar).Updates(map[string]any{"revoked_at": &now, "revoked_by": actorID}).Error
	})
	if err != nil {
		return err
	}
	s.emitAudit(ctx, actorID, types.AuditActionServiceAccountRoleSet, saID, map[string]any{"action": "revoke", "role_id": sar.RoleID})
	return nil
}

func (s *serviceAccountService) ListKeys(ctx context.Context, saID string) ([]*types.APIKey, error) {
	if _, err := requireTrustedWebSystemAdmin(ctx); err != nil {
		return nil, err
	}
	var keys []*types.APIKey
	err := s.db.WithContext(ctx).
		Where("holder_type = ? AND holder_id = ? AND revoked_at IS NULL", types.HolderTypeServiceAccount, strings.TrimSpace(saID)).
		Order("created_at DESC").
		Find(&keys).Error
	return keys, err
}

func (s *serviceAccountService) keyRoleIDs(ctx context.Context, saID string, saRoleIDs []string) ([]string, error) {
	var sa types.ServiceAccount
	if err := s.db.WithContext(ctx).Where("id = ? AND status = ?", saID, types.ServiceAccountStatusActive).First(&sa).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("active service account not found")
		}
		return nil, err
	}

	if len(saRoleIDs) == 0 {
		return nil, apperrors.NewBadRequestError("at least one service account role assignment is required")
	}
	type sarRow struct {
		ID     string `gorm:"column:id"`
		RoleID string `gorm:"column:role_id"`
	}
	var sarRows []sarRow
	err := s.db.WithContext(ctx).Raw(`
		SELECT sar.id, sar.role_id
		FROM service_account_roles sar
		JOIN roles r ON r.id = sar.role_id AND r.status = 'active' AND r.deleted_at IS NULL AND r.assignable_to_key = ?
		WHERE sar.service_account_id = ? AND sar.revoked_at IS NULL AND sar.id IN ?
	`, true, saID, saRoleIDs).Scan(&sarRows).Error
	if err != nil {
		return nil, err
	}
	if len(sarRows) != len(saRoleIDs) {
		return nil, apperrors.NewBadRequestError("one or more role assignments are inactive or not assignable to keys")
	}

	roleIDs := make([]string, 0, len(sarRows))
	for _, r := range sarRows {
		roleIDs = append(roleIDs, r.RoleID)
	}
	return roleIDs, nil
}

func (s *serviceAccountService) PreviewKeyScope(ctx context.Context, saID string, req interfaces.IssueServiceAccountKeyRequest) (*interfaces.CredentialScopePreview, error) {
	if _, err := requireTrustedWebSystemAdmin(ctx); err != nil {
		return nil, err
	}
	ids, err := s.keyRoleIDs(ctx, strings.TrimSpace(saID), normalizeStringList(req.ServiceAccountRoleIDs))
	if err != nil {
		return nil, err
	}
	return computeCredentialScopePreview(ctx, s.db, ids, req.KnowledgeBaseIDs, req.ActionMode, req.AllowedActions, true, false)
}

func (s *serviceAccountService) IssueKey(ctx context.Context, saID string, req interfaces.IssueServiceAccountKeyRequest) (*interfaces.APIKeyCreateResult, error) {
	actorID, err := requireTrustedWebSystemAdmin(ctx)
	if err != nil {
		return nil, err
	}
	saID = strings.TrimSpace(saID)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, apperrors.NewBadRequestError("key name is required")
	}
	saRoleIDs := normalizeStringList(req.ServiceAccountRoleIDs)
	roleIDs, err := s.keyRoleIDs(ctx, saID, saRoleIDs)
	if err != nil {
		return nil, err
	}
	capabilities := types.NormalizeAPIKeyCapabilities(types.StringArray(req.Capabilities))
	if !types.ValidKeyCapabilities(types.APIKeyScopeApplication, req.Capabilities) {
		return nil, apperrors.NewBadRequestError("invalid application key capabilities")
	}
	kbIDs := normalizeAPIKeyIDs(req.KnowledgeBaseIDs)
	if needsKnowledgeBaseForCapabilities(capabilities) && len(kbIDs) == 0 {
		return nil, apperrors.NewBadRequestError("select at least one knowledge base for non-IAM capabilities")
	}
	if len(kbIDs) > 0 {
		if err := verifyKBsGrantedToRoles(ctx, s.db, roleIDs, kbIDs); err != nil {
			return nil, err
		}
	}
	actionMode, allowedActions, err := normalizeCredentialActionFilter(req.ActionMode, req.AllowedActions, true)
	if err != nil {
		return nil, err
	}
	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		if !req.ExpiresAt.After(time.Now()) {
			return nil, apperrors.NewBadRequestError("expiry must be in the future")
		}
		utc := req.ExpiresAt.UTC()
		expiresAt = &utc
	}

	token, err := generateAPIKeyToken()
	if err != nil {
		return nil, err
	}
	holderID := saID
	key := &types.APIKey{
		HolderType:          types.HolderTypeServiceAccount,
		HolderID:            &holderID,
		ActionMode:          actionMode,
		AllowedActions:      allowedActions,
		AuthorizationStatus: types.CredentialRoleBound,
		ScopeType:           types.APIKeyScopeApplication,
		Name:                name,
		KeyHash:             hashAPIKey(token),
		APIKey:              token,
		KnowledgeBaseIDs:    kbIDs,
		Capabilities:        capabilities,
		ExpiresAt:           expiresAt,
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(key).Error; err != nil {
			return err
		}
		bindings := make([]types.APIKeyRole, 0, len(saRoleIDs))
		for _, sarID := range saRoleIDs {
			idCopy := sarID
			bindings = append(bindings, types.APIKeyRole{
				ID:                   uuid.NewString(),
				APIKeyID:             key.ID,
				ServiceAccountRoleID: &idCopy,
			})
		}
		return tx.Create(&bindings).Error
	})
	if err != nil {
		return nil, err
	}
	s.emitAudit(ctx, actorID, types.AuditActionServiceAccountKeyIssued, saID, map[string]any{
		"api_key_id":   key.ID,
		"name":         key.Name,
		"capabilities": capabilities,
	})
	return &interfaces.APIKeyCreateResult{APIKey: key, Token: token}, nil
}

func (s *serviceAccountService) RevokeKey(ctx context.Context, saID string, keyID uint64) error {
	actorID, err := requireTrustedWebSystemAdmin(ctx)
	if err != nil {
		return err
	}
	saID = strings.TrimSpace(saID)
	now := time.Now().UTC()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&types.APIKey{}).
			Where("id = ? AND holder_type = ? AND holder_id = ? AND revoked_at IS NULL", keyID, types.HolderTypeServiceAccount, saID).
			Updates(map[string]any{"revoked_at": &now, "authorization_status": types.CredentialRevoked, "updated_at": now})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return apperrors.NewNotFoundError("service account API key not found")
		}
		return tx.Where("api_key_id = ?", keyID).Delete(&types.APIKeyRole{}).Error
	})
	if err != nil {
		return err
	}
	s.emitAudit(ctx, actorID, types.AuditActionServiceAccountKeyRevoked, saID, map[string]any{"api_key_id": keyID})
	return nil
}
