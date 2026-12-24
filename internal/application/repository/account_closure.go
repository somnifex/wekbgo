package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
)

// The digest belongs to one live session. A later challenge supersedes it.
func (r *userRepository) SaveClosureProof(ctx context.Context, user *types.User, session, digest string) error {
	result := r.db.WithContext(ctx).Exec(`UPDATE auth_tokens SET close_digest=?,close_expires_at=now()+interval '3 minutes'
 WHERE id=? AND user_id=? AND token_type='access_token' AND NOT is_revoked AND expires_at>now()
 AND EXISTS(SELECT 1 FROM users WHERE id=? AND is_active AND deleted_at IS NULL AND password_hash=? AND oidc_subject=? AND oidc_issuer=?)`, digest, session, user.ID, user.ID, user.PasswordHash, user.OIDCSubject, user.OIDCIssuer)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return types.ErrReauthentication
	}
	return nil
}

func (r *userRepository) CloseAccount(ctx context.Context, proof types.AccountClosure) error {
	uid := proof.UserID
	if uid == "" || proof.SessionID == "" || proof.Proof == "" {
		return types.ErrReauthentication
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		admins, err := lockSystemAdmins(tx)
		if err != nil {
			return err
		}
		var user types.User
		if err := lockUserRows(tx).Where("id=? AND is_active", uid).Take(&user).Error; err != nil {
			return types.ErrReauthentication
		}
		result := tx.Exec(`UPDATE auth_tokens SET close_digest=NULL,close_expires_at=NULL WHERE id=? AND user_id=? AND token_type='access_token' AND NOT is_revoked AND expires_at>clock_timestamp() AND close_digest=? AND close_expires_at>clock_timestamp()`, proof.SessionID, uid, proof.Proof)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return types.ErrReauthentication
		}
		blockers := &types.ClosureBlockers{LastAdmin: user.IsSystemAdmin && activeSystemAdminCount(admins) <= 1, KnowledgeBases: []string{}, APIKeys: []uint64{}}
		if err := tx.Raw(`SELECT id FROM api_keys WHERE owner_id=? AND scope_type='application' AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at>now()) AND capabilities @> '["manage_kbs"]'::jsonb ORDER BY id FOR UPDATE`, uid).Scan(&blockers.APIKeys).Error; err != nil {
			return err
		}
		// Lock every affected policy in the same order as the revocation trigger.
		if err := tx.Exec(`SELECT p.kb_id FROM kb_permissions p WHERE p.settings->'members' @> jsonb_build_array(jsonb_build_object('user_id', ?::text)) ORDER BY p.kb_id FOR UPDATE OF p`, uid).Error; err != nil {
			return err
		}
		if err := tx.Raw(`SELECT p.kb_id FROM kb_permissions p JOIN knowledge_bases k ON k.id=p.kb_id AND k.deleted_at IS NULL
 WHERE p.settings->'members' @> jsonb_build_array(jsonb_build_object('user_id',?::text,'role','owner'))
 AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(p.settings->'members') m JOIN users u ON u.id=m->>'user_id' AND u.is_active AND u.deleted_at IS NULL WHERE m->>'role'='owner' AND u.id<>?) ORDER BY p.kb_id`, uid, uid).Scan(&blockers.KnowledgeBases).Error; err != nil {
			return err
		}
		if blockers.LastAdmin || len(blockers.KnowledgeBases) > 0 || len(blockers.APIKeys) > 0 {
			return blockers
		}
		for _, query := range []string{
			"UPDATE auth_tokens SET is_revoked=true,close_digest=NULL,close_expires_at=NULL WHERE user_id=?",
			"DELETE FROM user_kb_pins WHERE user_id=?",
			"DELETE FROM user_resource_favorites WHERE user_id=?",
			"UPDATE api_keys SET owner_id=NULL WHERE owner_id=?",
		} {
			if err := tx.Exec(query, uid).Error; err != nil {
				return err
			}
		}
		alias := "closed-" + uuid.NewString()
		now := time.Now()
		// The account lifecycle trigger removes memberships and advances each revision.
		if err := tx.Model(&user).Updates(map[string]any{"username": alias, "email": alias + "@invalid.invalid", "password_hash": "", "avatar": "", "preferences": "{}", "is_system_admin": false, "is_active": false, "oidc_subject": "", "oidc_issuer": "", "deleted_at": now, "updated_at": now}).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO audit_logs(actor_user_id,action,target_type,target_id,scope_type) VALUES (?,'account.close','user',?,'system')`, uid, uid).Error
	})
}
