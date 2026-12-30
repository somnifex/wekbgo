package access

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
)

// TaskScope 固定入队时的操作与资源。仅保存任务摘要，避免在数据库中重复保存文档和凭据。
type TaskScope struct {
	ID                       string `gorm:"primaryKey"`
	Kind, SourceID, TargetID string
	CreateTarget             bool
	UserID                   string
	KeyID                    uint64
	MappingVersion           int64
	PayloadHash              string
	CreatedAt                time.Time
}

func taskDigest(payload []byte) string { return fmt.Sprintf("%x", sha256.Sum256(payload)) }
func (s TaskScope) valid() bool {
	if s.ID == "" || s.SourceID == "" || (s.UserID == "" && s.KeyID == 0) {
		return false
	}
	switch s.Kind {
	case types.TypeFAQImport, types.TypeRetrievalEvaluation, types.TypeAssociationBuild:
		return s.TargetID == "" && !s.CreateTarget
	case types.TypeKnowledgeMove:
		if s.CreateTarget {
			return false
		}
	case types.TypeKBClone:
	default:
		return false
	}
	return s.TargetID != "" && s.TargetID != s.SourceID
}

// CheckFAQImport applies the same mode-dependent requirements at submission and execution.
func CheckFAQImport(ctx context.Context, kbID, mode string) error {
	if mode != types.FAQBatchModeAppend && mode != types.FAQBatchModeReplace {
		return ErrForbidden
	}
	for _, action := range []policy.Action{policy.ContentEdit, policy.ContentDelete} {
		if action == policy.ContentDelete && mode != types.FAQBatchModeReplace {
			break
		}
		ok, err := CheckPolicy(ctx, kbID, action)
		if err != nil {
			return err
		}
		if !ok {
			return ErrForbidden
		}
	}
	return nil
}

func (row TaskScope) checkFAQ(ctx context.Context, payload []byte) error {
	var request struct {
		TaskID string `json:"task_id"`
		KBID   string `json:"kb_id"`
		Mode   string
	}
	if json.Unmarshal(payload, &request) != nil || request.TaskID != row.ID || request.KBID != row.SourceID {
		return ErrForbidden
	}
	return CheckFAQImport(ctx, row.SourceID, request.Mode)
}

func RecordTask(ctx context.Context, row TaskScope, payload []byte) error {
	return RecordTaskTx(ctx, nil, row, payload)
}
func RecordTaskTx(ctx context.Context, tx *gorm.DB, row TaskScope, payload []byte) error {
	p, _ := ctx.Value(policyKey{}).(*requestPolicy)
	if p == nil || p.store.DB == nil || len(payload) == 0 {
		return ErrForbidden
	}
	actor := types.CallerFromContext(ctx)
	row.UserID = actor.UserID
	row.KeyID = actor.KeyID
	if row.KeyID != 0 && row.UserID != "" {
		row.MappingVersion, _ = ctx.Value(types.IdentityMappingVersionKey).(int64)
		if row.MappingVersion == 0 || types.PrincipalAuthSourceFromContext(ctx) != types.AuthSourceAPISignedToken {
			return ErrForbidden
		}
	}
	if !row.valid() || !authenticatedRequest(ctx) {
		return ErrForbidden
	}
	if row.Kind == types.TypeAssociationBuild {
		if tx == nil || row.checkAssociation(ctx, payload) != nil {
			return ErrForbidden
		}
	} else if row.Kind == types.TypeRetrievalEvaluation {
		if tx == nil {
			return ErrForbidden
		}
		for _, a := range []policy.Action{policy.EvaluationRun, policy.EvaluationView, policy.SearchExecute} {
			if ok, err := CheckPolicy(ctx, row.SourceID, a); err != nil || !ok {
				return ErrForbidden
			}
		}
	} else if row.Kind != types.TypeFAQImport {
		g, ok := ctx.Value(types.KBTransferContextKey).(kbTransferGrant)
		if !ok || g.caller != actor || g.source != row.SourceID || g.target != row.TargetID || g.taskID != row.ID || g.create != row.CreateTarget || (g.operation == KBTransferClone) != (row.Kind == types.TypeKBClone) {
			return ErrForbidden
		}
	} else {
		if !HasKBGrant(ctx, row.SourceID, types.KBWrite) {
			return ErrForbidden
		}
		if err := row.checkFAQ(WithPolicy(ctx, p.store, policy.ContentEdit), payload); err != nil {
			return err
		}
	}
	row.PayloadHash = taskDigest(payload)
	if tx == nil {
		tx = p.store.DB
	}
	return tx.WithContext(ctx).Create(&row).Error
}
func (s TaskScope) matches(kind, source, target string) bool {
	return s.valid() && s.Kind == kind && s.SourceID == source && s.TargetID == target
}

// CheckTaskProgress 不信任缓存内的库 ID。只有发起者可以查看尚未创建目标库的进度。
func CheckTaskProgress(ctx context.Context, id, kind, source, target string) bool {
	p, _ := ctx.Value(policyKey{}).(*requestPolicy)
	if p == nil || p.store.DB == nil {
		return false
	}
	var s TaskScope
	if p.store.DB.WithContext(ctx).Where("id=?", id).Take(&s).Error != nil || !s.matches(kind, source, target) {
		return false
	}
	if ok, err := CheckPolicy(ctx, source, policy.TaskView); err != nil || !ok {
		return false
	}
	if target == "" {
		return true
	}
	if s.CreateTarget {
		var count int64
		if err := p.store.DB.WithContext(ctx).Unscoped().Model(&types.KnowledgeBase{}).Where("id=?", target).Count(&count).Error; err != nil {
			return false
		}
		if count == 0 {
			a := types.CallerFromContext(ctx)
			return a.UserID == s.UserID && a.KeyID == s.KeyID
		}
	}
	ok, err := CheckPolicy(ctx, target, policy.TaskView)
	return err == nil && ok
}

type creationScopeKey struct{}

// CreationScope 仅供建库事务使用，不能把新建库追加到密钥的访问范围中。
func CreationScope(ctx context.Context) (types.APIKeyScope, bool) {
	if s, ok := ctx.Value(creationScopeKey{}).(types.APIKeyScope); ok {
		return s, true
	}
	return types.APIKeyScopeFromContext(ctx)
}

// IsRecordedTask distinguishes a revoked job from a mismatched queue payload.
// Only the former may update progress or clear a running marker.
func IsRecordedTask(ctx context.Context, db *gorm.DB, task TaskScope, payload []byte) bool {
	if db == nil || task.ID == "" || authenticatedRequest(ctx) {
		return false
	}
	var row TaskScope
	return db.WithContext(ctx).Where("id=?", task.ID).Take(&row).Error == nil && row.matches(task.Kind, task.SourceID, task.TargetID) && row.CreateTarget == task.CreateTarget && row.PayloadHash == taskDigest(payload)
}

// ResumeTask 在独立上下文中复核当前权限。工作线程只接收固定任务需要的身份和资源绑定。
func ResumeTask(ctx context.Context, db *gorm.DB, task TaskScope, payload []byte) (context.Context, error) {
	if db == nil || task.ID == "" || authenticatedRequest(ctx) {
		return ctx, ErrForbidden
	}
	var row TaskScope
	if err := db.WithContext(ctx).Where("id=?", task.ID).Take(&row).Error; err != nil {
		return ctx, err
	}
	if !row.matches(task.Kind, task.SourceID, task.TargetID) || row.CreateTarget != task.CreateTarget || row.PayloadHash != taskDigest(payload) {
		return ctx, ErrForbidden
	}
	check := WithPolicy(ctx, PermissionStore{DB: db}, policy.TaskView)
	if row.UserID != "" {
		var u types.User
		if err := db.WithContext(ctx).Select("id, is_system_admin").Where("id=? AND is_active", row.UserID).Take(&u).Error; err != nil {
			return ctx, err
		}
		check = context.WithValue(check, types.UserIDContextKey, u.ID)
		check = types.WithPrincipal(check, types.Principal{Type: types.PrincipalWebUser, ID: u.ID})
		if row.KeyID == 0 {
			check = context.WithValue(check, types.SystemAdminContextKey, u.IsSystemAdmin)
			check = types.WithPrincipalAuthSource(check, types.AuthSourceWeb)
		}
		ctx = context.WithValue(ctx, types.UserIDContextKey, u.ID)
	}
	if row.KeyID != 0 {
		var k types.APIKey
		if err := db.WithContext(ctx).Where("id=? AND scope_type=? AND authorization_status=? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at>?)", row.KeyID, types.APIKeyScopeApplication, types.CredentialRoleBound, time.Now()).Take(&k).Error; err != nil {
			return ctx, err
		}
		holderID := ""
		if k.HolderID != nil {
			holderID = *k.HolderID
		} else if k.HolderUserID != nil {
			holderID = *k.HolderUserID
		}
		scope := types.APIKeyScope{
			KeyID:            k.ID,
			ScopeType:        k.ScopeType,
			Name:             k.Name,
			HolderType:       k.HolderType,
			HolderID:         holderID,
			ActionMode:       k.ActionMode,
			AllowedActions:   k.AllowedActions,
			Capabilities:     k.Capabilities,
			KnowledgeBaseIDs: k.KnowledgeBaseIDs,
		}
		principal := types.Principal{Type: types.PrincipalApplication, ID: fmt.Sprint(k.ID)}
		if row.Kind == types.TypeFAQImport && !scope.HasCapability(types.APIKeyCapabilityIngest) {
			return ctx, ErrForbidden
		}
		if row.UserID != "" {
			var mapping types.SystemSetting
			if row.MappingVersion == 0 || db.WithContext(ctx).Select("updated_at").Where("key=? AND is_secret", types.IdentityMappingKey(row.KeyID)).Take(&mapping).Error != nil || mapping.UpdatedAt.UnixMicro() != row.MappingVersion {
				return ctx, ErrForbidden
			}
			principal.ActingVia = "user:" + row.UserID
			check = types.WithPrincipalAuthSource(check, types.AuthSourceAPISignedToken)
		}
		check = types.WithPrincipal(types.WithAPIKeyScope(check, scope), principal)
		ctx = types.WithAuditAPIKey(ctx, types.AuditAPIKey{ID: k.ID, Name: k.Name})
		if row.CreateTarget {
			ctx = context.WithValue(ctx, creationScopeKey{}, scope)
		}
	}
	allowed := func(id string, a policy.Action) bool { ok, err := CheckPolicy(check, id, a); return err == nil && ok }
	if row.Kind == types.TypeAssociationBuild {
		if err := row.checkAssociation(check, payload); err != nil {
			return ctx, err
		}
		var kb types.KnowledgeBase
		if err := db.WithContext(ctx).Where("id=?", row.SourceID).Take(&kb).Error; err != nil {
			return ctx, err
		}
		check = WithPolicyAction(check, policy.KBView)
		grant, err := ResolveKB(check, &kb, types.KBRead)
		if err != nil {
			return ctx, err
		}
		return grant.WithGrant(check), nil
	}
	if row.Kind == types.TypeRetrievalEvaluation {
		if scope, ok := types.APIKeyScopeFromContext(check); ok && (!scope.HasCapability(types.APIKeyCapabilityRetrieve) || !scope.HasCapability(types.APIKeyCapabilityRunEvaluations)) {
			return ctx, ErrForbidden
		}
		if !allowed(row.SourceID, policy.EvaluationRun) || !allowed(row.SourceID, policy.EvaluationView) {
			return ctx, ErrForbidden
		}
		var kb types.KnowledgeBase
		if err := db.WithContext(check).Where("id=?", row.SourceID).Take(&kb).Error; err != nil {
			return ctx, err
		}
		check = WithPolicyAction(check, policy.SearchExecute)
		grant, err := ResolveKB(check, &kb, types.KBRead)
		if err != nil {
			return ctx, err
		}
		return grant.WithGrant(check), nil
	}
	if row.Kind == types.TypeFAQImport {
		return ctx, row.checkFAQ(check, payload)
	}
	op := KBTransferClone
	if row.Kind == types.TypeKnowledgeMove {
		op = KBTransferMove
	}
	if transferAPIScope(check, row.SourceID, row.TargetID, op, row.CreateTarget) != nil || !allowed(row.SourceID, policy.AssetDownload) || (op == KBTransferMove && (!allowed(row.SourceID, policy.ContentEdit) || !allowed(row.SourceID, policy.ContentDelete))) {
		return ctx, ErrForbidden
	}
	// 首次建库只允许使用服务端预留的 ID。若已经建库，重试必须重新取得目标库授权。
	if row.CreateTarget {
		var count int64
		if err := db.WithContext(ctx).Unscoped().Model(&types.KnowledgeBase{}).Where("id=?", row.TargetID).Count(&count).Error; err != nil {
			return ctx, err
		}
		if count == 0 {
			return context.WithValue(ctx, verifiedTransferKey{}, row), nil
		}
	}
	if !allowed(row.TargetID, policy.ContentEdit) || (op == KBTransferClone && !allowed(row.TargetID, policy.ContentDelete)) {
		return ctx, ErrForbidden
	}
	return context.WithValue(ctx, verifiedTransferKey{}, row), nil
}

// 只有成功复核过持久化任务的工作线程可以取得来源和目标的操作权限。
type verifiedTransferKey struct{}
