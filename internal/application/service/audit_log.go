package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

type auditLogService struct {
	repo interfaces.AuditLogRepository
	now  func() time.Time
}

// NewAuditLogService constructs the production service.
func NewAuditLogService(repo interfaces.AuditLogRepository) interfaces.AuditLogService {
	return &auditLogService{repo: repo, now: time.Now}
}

const denyDedupWindow = 1 * time.Minute

// Log is the canonical write path. The repo's Create defaults
// CreatedAt at the SQL level, but we also fill it here so tests and
// callers that read entry.CreatedAt right after Log() get a sensible
// value without round-tripping through the database.
func (s *auditLogService) Log(ctx context.Context, entry *types.AuditLog) error {
	if entry == nil {
		return fmt.Errorf("audit log: nil entry")
	}
	if entry.Action == "" {
		return fmt.Errorf("audit log: action is required")
	}
	if entry.Outcome == "" {
		entry.Outcome = types.AuditOutcomeSuccess
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = s.now()
	}
	if err := s.repo.Create(ctx, entry); err != nil {
		logger.ErrorWithFields(ctx, err, map[string]interface{}{
			"audit_action": entry.Action,
			"audit_target": entry.TargetID,
		})
		return err
	}
	return nil
}

func (s *auditLogService) LogDenied(
	ctx context.Context,
	c *gin.Context,

	actorUserID, actorRole string,
	requiredRole string,
) error {
	rawPath := ""
	requestMethod := ""
	// dedupPath keys both the sliding-window dedup AND the persisted
	// request_path column. We prefer the route TEMPLATE (gin's
	// c.FullPath, e.g. "/api/v1/knowledge-bases/:id") over the raw URL:
	// without this, an attacker iterating UUIDs in the URL produces a
	// fresh dedup key per request, defeating the window and ballooning
	// audit_logs. The raw URL is preserved inside the Details JSON for
	// forensics, so we don't lose "which resource was probed".
	dedupPath := ""
	if c != nil && c.Request != nil {
		rawPath = c.Request.URL.Path
		requestMethod = c.Request.Method
		dedupPath = c.FullPath()
		if dedupPath == "" {
			// No matched route (e.g. 404 path that still hit the
			// middleware via a catch-all). Fall back to the raw path so
			// the row remains non-empty for the audit reader.
			dedupPath = rawPath
		}
	}

	// Dedup probe: skip the durable write if this exact tuple already
	// has a row in the trailing window. Failure here is non-fatal —
	// degraded behaviour is "write a duplicate" which is preferable to
	// "skip the audit because the count failed".
	since := s.now().Add(-denyDedupWindow)
	if n, err := s.repo.CountSinceForDedup(
		ctx, actorUserID, types.AuditActionAccessDenied, dedupPath, since,
	); err == nil && n > 0 {
		return nil
	}

	detailsMap := map[string]string{"required_role": string(requiredRole)}
	if rawPath != "" && rawPath != dedupPath {
		detailsMap["raw_path"] = rawPath
	}
	details, _ := json.Marshal(detailsMap)
	return s.Log(ctx, &types.AuditLog{

		ActorUserID:   actorUserID,
		ActorRole:     actorRole,
		Action:        types.AuditActionAccessDenied,
		RequestPath:   dedupPath,
		RequestMethod: requestMethod,
		Outcome:       types.AuditOutcomeDenied,
		Details:       types.JSON(details),
	})
}

func (s *auditLogService) List(
	ctx context.Context,

	q *interfaces.AuditLogQuery,
) ([]*types.AuditLog, error) {
	return s.repo.List(ctx, q)
}

// Purge deletes rows whose created_at is strictly older than
// `retentionDays` ago. retentionDays <= 0 short-circuits — operators
// who configured no retention pay zero database round-trips.
//
// The cutoff is computed off the service's clock (s.now) so tests
// can drive deterministic horizons without touching wall time.
//
// We intentionally do NOT batch the DELETE: at the volumes audit_logs
// realistically reaches in a 24h window, a single DELETE-with-index
// finishes in well under a second on Postgres. If the table ever
// grows large enough that a single sweep blocks vacuum, the repo
// helper is the place to add LIMIT-style chunking — the service stays
// simple.
func (s *auditLogService) Purge(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		return 0, nil
	}
	cutoff := s.now().Add(-time.Duration(retentionDays) * 24 * time.Hour)
	return s.repo.DeleteOlderThan(ctx, cutoff)
}
