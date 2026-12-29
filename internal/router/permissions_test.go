package router

import (
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"testing"
)

func TestPermissionRoutes(t *testing.T) {
	for _, test := range []struct {
		method, path string
		want         policy.Action
	}{
		{"GET", "/knowledge-bases/:id/document-updates", policy.AssetView},
		{"GET", "/knowledge-bases/:id/document-updates/compare", policy.AssetView},
		{"POST", "/knowledge-bases/:id/document-updates/batch", policy.AssetView},
		{"POST", "/knowledge-bases/:id/document-updates/detect", policy.ContentEdit},
		{"GET", "/knowledge-bases/:id/knowledge/:knowledge_id/versions", policy.AssetView},
		{"POST", "/knowledge-bases/:id/knowledge/:knowledge_id/versions", policy.AssetUpload},
		{"GET", "/knowledge-bases/:id/knowledge/:knowledge_id/versions/:number/download", policy.AssetDownload},
		{"POST", "/knowledge-bases/:id/knowledge/:knowledge_id/versions/:number/restore", policy.ContentEdit},
		{"GET", "/me/access-summary", policy.KBView},
		{"GET", "/me/knowledge-base-permissions", policy.KBView},
		{"GET", "/knowledge-bases/:id/files", policy.AssetPreview},
		{"GET", "/knowledge-bases/:id/files/download", policy.AssetDownload},
		{"GET", "/knowledge/:id/preview", policy.AssetPreview}, {"GET", "/knowledge/:id/download", policy.AssetDownload},
		{"GET", "/knowledge/batch", policy.SearchCitationView}, {"GET", "/knowledge/search", policy.AssetView},
		{"GET", "/knowledge-bases/:id/graph/overview", policy.SearchExecute},
		{"POST", "/knowledge-bases/:id/graph/search", policy.SearchExecute},
		{"POST", "/knowledge-bases/:id/graph-search", policy.SearchExecute},
		{"POST", "/knowledge-search", policy.SearchExecute}, {"POST", "/knowledge-bases/:id/knowledge/manual", policy.AssetUpload},
		{"DELETE", "/knowledge-bases/:id/knowledge", policy.ContentDelete}, {"GET", "/knowledge-bases/:id/permissions", policy.MemberView},
		{"PUT", "/knowledge-bases/:id/permissions", policy.MemberManage}, {"DELETE", "/knowledge-bases/:id", policy.KBDelete},
		{"PUT", "/knowledge-bases/:id", policy.KBConfigure}, {"GET", "/knowledge-bases/:id/activity", policy.KBAuditView},
		{"POST", "/knowledge-bases/:id/rebuild-index", policy.IndexRebuild}, {"POST", "/knowledge/:id/cancel-parse", policy.TaskCancel},
		{"GET", "/knowledge/:id/stages", policy.TaskView}, {"POST", "/knowledge/batch-delete", policy.ContentDelete},
	} {
		if got := routeAction("/api/v1"+test.path, test.method); got != test.want {
			t.Errorf("%s got %s want %s", test.path, got, test.want)
		}
	}
}
