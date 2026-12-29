package types

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAuditAction_DotNamespaceConvention ensures every AuditAction
// constant follows the dot-namespaced `<area>.<event>` convention
// documented at the top of audit_log.go. Future PRs that add actions
// must keep this invariant so audit-log consumers can prefix-filter
// by area.
func TestAuditAction_DotNamespaceConvention(t *testing.T) {
	all := []AuditAction{
		// RBAC events (#1427).
		AuditActionAccessDenied,
		// Vector store events (#1440).
		AuditActionVectorStoreCreated,
		AuditActionVectorStoreUpdated,
		AuditActionVectorStoreDeleted,
		// OpenSearch events (#1440).
		AuditActionOpenSearchIndexCreated,
		AuditActionOpenSearchIndexDeleted,
		AuditActionOpenSearchReindexExecuted,
		// System administration and settings events.
		AuditActionSystemSettingChanged,
		AuditActionSystemAdminPromoted,
		AuditActionSystemAdminRevoked,
		AuditActionSystemUserPasswordReset,
		AuditActionSystemQueueTaskRetried,
		AuditActionSystemQueueTaskDeleted,
		AuditActionSystemQueueTaskRunNow,
		AuditActionSystemQueueTaskCancelled,
		AuditActionSystemQueueArchivedRetried,
		AuditActionSystemQueueArchivedPurged,
	}
	for _, a := range all {
		s := string(a)
		area, event, ok := strings.Cut(s, ".")
		assert.True(t, ok,
			"action %q must contain exactly one dot separator", s)
		assert.NotEmpty(t, area, "action %q has empty area", s)
		assert.NotEmpty(t, event, "action %q has empty event", s)
	}
}

// TestAuditAction_VectorStoreNamespacePrefix verifies that audit readers
// can filter all vector store lifecycle events by the vector_store prefix.
func TestAuditAction_VectorStoreNamespacePrefix(t *testing.T) {
	cases := []AuditAction{
		AuditActionVectorStoreCreated,
		AuditActionVectorStoreUpdated,
		AuditActionVectorStoreDeleted,
	}
	for _, a := range cases {
		assert.True(t,
			strings.HasPrefix(string(a), "vector_store."),
			"expected %q to start with 'vector_store.'", a,
		)
	}
}

// TestAuditAction_OpenSearchNamespacePrefix keeps index events under
// opensearch even when the same operation also emits a vector store event.
func TestAuditAction_OpenSearchNamespacePrefix(t *testing.T) {
	cases := []AuditAction{
		AuditActionOpenSearchIndexCreated,
		AuditActionOpenSearchIndexDeleted,
		AuditActionOpenSearchReindexExecuted,
	}
	for _, a := range cases {
		assert.True(t,
			strings.HasPrefix(string(a), "opensearch."),
			"expected %q to start with 'opensearch.'", a,
		)
	}
}

// TestAuditAction_NoCollisionsAcrossNamespaces ensures no two
// AuditAction constants share the same wire string. A duplicate would
// silently merge two logical events into one entry in the audit-log
// UI, defeating the dot-namespace convention.
func TestAuditAction_NoCollisionsAcrossNamespaces(t *testing.T) {
	seen := make(map[AuditAction]string)
	register := func(name string, a AuditAction) {
		t.Helper()
		if prev, exists := seen[a]; exists {
			t.Fatalf("collision: %s and %s both map to %q", prev, name, a)
		}
		seen[a] = name
	}
	register("AuditActionAccessDenied", AuditActionAccessDenied)
	register("AuditActionVectorStoreCreated", AuditActionVectorStoreCreated)
	register("AuditActionVectorStoreUpdated", AuditActionVectorStoreUpdated)
	register("AuditActionVectorStoreDeleted", AuditActionVectorStoreDeleted)
	register("AuditActionOpenSearchIndexCreated", AuditActionOpenSearchIndexCreated)
	register("AuditActionOpenSearchIndexDeleted", AuditActionOpenSearchIndexDeleted)
	register("AuditActionOpenSearchReindexExecuted", AuditActionOpenSearchReindexExecuted)
	register("AuditActionSystemSettingChanged", AuditActionSystemSettingChanged)
	register("AuditActionSystemAdminPromoted", AuditActionSystemAdminPromoted)
	register("AuditActionSystemAdminRevoked", AuditActionSystemAdminRevoked)
	register("AuditActionSystemUserPasswordReset", AuditActionSystemUserPasswordReset)
	register("AuditActionSystemUserCreated", AuditActionSystemUserCreated)
	register("AuditActionSystemQueueTaskRetried", AuditActionSystemQueueTaskRetried)
	register("AuditActionSystemQueueTaskDeleted", AuditActionSystemQueueTaskDeleted)
	register("AuditActionSystemQueueTaskRunNow", AuditActionSystemQueueTaskRunNow)
	register("AuditActionSystemQueueTaskCancelled", AuditActionSystemQueueTaskCancelled)
	register("AuditActionSystemQueueArchivedRetried", AuditActionSystemQueueArchivedRetried)
	register("AuditActionSystemQueueArchivedPurged", AuditActionSystemQueueArchivedPurged)
}

func TestAuditAction_SystemNamespacePrefix(t *testing.T) {
	cases := []AuditAction{
		AuditActionSystemSettingChanged,
		AuditActionSystemAdminPromoted,
		AuditActionSystemAdminRevoked,
		AuditActionSystemUserPasswordReset,
		AuditActionSystemUserCreated,
		AuditActionSystemQueueTaskRetried,
		AuditActionSystemQueueTaskDeleted,
		AuditActionSystemQueueTaskRunNow,
		AuditActionSystemQueueTaskCancelled,
		AuditActionSystemQueueArchivedRetried,
		AuditActionSystemQueueArchivedPurged,
	}
	for _, a := range cases {
		assert.True(t,
			strings.HasPrefix(string(a), "system."),
			"expected %q to start with 'system.'", a,
		)
	}
}

// TestAuditAction_SystemWireValues pins the exact wire strings for
// the system.* actions. Audit-log consumers (Langfuse exporters,
// the new frontend platform audit drawer, future SIEM integrations)
// match on these strings; changing them is a breaking change.
func TestAuditAction_SystemWireValues(t *testing.T) {
	cases := []struct {
		constant AuditAction
		wire     string
	}{
		{AuditActionSystemSettingChanged, "system.setting_changed"},
		{AuditActionSystemAdminPromoted, "system.admin_promoted"},
		{AuditActionSystemAdminRevoked, "system.admin_revoked"},
		{AuditActionSystemUserPasswordReset, "system.user_password_reset"},
		{AuditActionSystemUserCreated, "system.user_created"},
		{AuditActionSystemQueueTaskRetried, "system.queue_task_retried"},
		{AuditActionSystemQueueTaskDeleted, "system.queue_task_deleted"},
		{AuditActionSystemQueueTaskRunNow, "system.queue_task_run_now"},
		{AuditActionSystemQueueTaskCancelled, "system.queue_task_cancelled"},
		{AuditActionSystemQueueArchivedRetried, "system.queue_archived_retried"},
		{AuditActionSystemQueueArchivedPurged, "system.queue_archived_purged"},
	}
	for _, c := range cases {
		assert.Equal(t, c.wire, string(c.constant))
	}
}

// TestAuditAction_Phase3WireValues protects the exact vector store and
// OpenSearch action strings consumed by audit readers.
func TestAuditAction_Phase3WireValues(t *testing.T) {
	cases := []struct {
		constant AuditAction
		wire     string
	}{
		{AuditActionVectorStoreCreated, "vector_store.created"},
		{AuditActionVectorStoreUpdated, "vector_store.updated"},
		{AuditActionVectorStoreDeleted, "vector_store.deleted"},
		{AuditActionOpenSearchIndexCreated, "opensearch.index_created"},
		{AuditActionOpenSearchIndexDeleted, "opensearch.index_deleted"},
		{AuditActionOpenSearchReindexExecuted, "opensearch.reindex_executed"},
	}
	for _, c := range cases {
		assert.Equal(t, c.wire, string(c.constant))
	}
}
