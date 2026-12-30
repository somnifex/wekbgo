package router

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
)

func permissionContext(store access.PermissionStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := access.WithPolicy(c.Request.Context(), store, routeAction(c.FullPath(), c.Request.Method))
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func routeAction(path, method string) policy.Action {
	path = strings.TrimPrefix(path, "/api/v1")
	switch {
	case strings.HasPrefix(path, "/knowledge-bases/:id/associations/entities/"):
		return policy.GraphEntityManage
	case strings.HasPrefix(path, "/knowledge-bases/:id/associations/"):
		switch {
		case method == "GET":
			return policy.TaskView
		case strings.HasSuffix(path, "/cancel"):
			return policy.TaskCancel
		case strings.HasSuffix(path, "/retry"):
			return policy.TaskRetry
		default:
			return policy.IndexRebuild
		}
	case path == "/knowledge-bases/:id/retrieval/indexes/rebuild":
		return policy.IndexRebuild
	case path == "/knowledge-bases/:id/retrieval/indexes":
		return policy.SearchDiagnostics
	case path == "/knowledge-bases/:id/retrieval/capabilities":
		return policy.SearchExecute
	case strings.HasPrefix(path, "/knowledge-bases/:id/graph/entities/"):
		return policy.GraphEntityManage
	case strings.HasPrefix(path, "/knowledge-bases/:id/evaluations/"):
		switch {
		case strings.HasSuffix(path, "/export"):
			return policy.EvaluationExport
		case strings.HasSuffix(path, "/cancel"):
			return policy.EvaluationManage
		case method == http.MethodGet || strings.HasSuffix(path, "/compare"):
			return policy.EvaluationView
		case strings.Contains(path, "/datasets"):
			return policy.EvaluationDataset
		default:
			return policy.EvaluationRun
		}

	case path == "/knowledge-bases/:id/document-updates/batch":
		// 具体动作由 ResolveDocumentUpdates 根据请求体逐项鉴权。
		return policy.AssetView
	case strings.HasPrefix(path, "/knowledge-bases/:id/document-updates"):
		if method == http.MethodGet {
			return policy.AssetView
		}
		return policy.ContentEdit
	case path == "/knowledge-bases/:id/knowledge/:knowledge_id/versions":
		if method == http.MethodGet {
			return policy.AssetView
		}
		return policy.AssetUpload
	case path == "/knowledge-bases/:id/knowledge/:knowledge_id/versions/:number/restore":
		return policy.ContentEdit
	case strings.HasPrefix(path, "/initialization/"), strings.HasSuffix(path, "/profile/generate"):
		return policy.KBConfigure
	case path == "/knowledge-bases/:id/knowledge" && method == http.MethodDelete:
		return policy.ContentDelete
	case strings.Contains(path, "/datasources"):
		return policy.KBDataSourceManage
	case path == "/knowledge/search":
		return policy.AssetView
	case strings.HasSuffix(path, "/duplicate"), strings.HasSuffix(path, "/export"), strings.HasSuffix(path, "/download"), strings.HasSuffix(path, "/batch-download"), path == "/knowledge-bases/copy":
		return policy.AssetDownload
	case strings.HasSuffix(path, "/preview"), strings.HasSuffix(path, "/files"), strings.Contains(path, "/files/"):
		return policy.AssetPreview
	case strings.HasSuffix(path, "/rebuild-index"):
		return policy.IndexRebuild
	case strings.HasSuffix(path, "/activity"):
		return policy.KBAuditView
	case strings.HasSuffix(path, "/permissions"):
		if method == http.MethodGet {
			return policy.MemberView
		}
		return policy.MemberManage
	case path == "/me/access-summary", path == "/me/knowledge-base-permissions":
		return policy.KBView
	case path == "/knowledge-bases", strings.HasSuffix(path, "/move-targets"):
		return policy.KBView
	case path == "/knowledge-bases/:id":
		if method == http.MethodGet {
			return policy.KBView
		}
		if method == http.MethodDelete {
			return policy.KBDelete
		}
		return policy.KBConfigure
	case path == "/knowledge-bases/:id/graph/paths":
		return policy.SearchExecute
	case path == "/knowledge-bases/:id/graph/overview" && method == http.MethodGet:
		return policy.SearchExecute
	case strings.HasSuffix(path, "/search"), strings.HasSuffix(path, "-search"), strings.Contains(path, "/mcp/"):
		return policy.SearchExecute
	case strings.HasSuffix(path, "/reparse"), strings.HasSuffix(path, "/batch-reparse"):
		return policy.AssetConvert
	case strings.HasSuffix(path, "/file"), strings.HasSuffix(path, "/url"), strings.HasSuffix(path, "/manual") && method == http.MethodPost:
		return policy.AssetUpload
	case path == "/knowledge/tags", path == "/knowledge/:id" && method == http.MethodPut:
		return policy.AssetMetadata
	case strings.HasSuffix(path, "/batch-delete"), method == http.MethodDelete:
		return policy.ContentDelete
	case strings.HasSuffix(path, "/stages"), strings.HasSuffix(path, "/spans"):
		return policy.TaskView
	case strings.HasSuffix(path, "/cancel-parse"):
		return policy.TaskCancel
	case path == "/knowledge/batch":
		return policy.SearchCitationView
	case method == http.MethodGet, strings.HasSuffix(path, "/images"):
		return policy.AssetView
	default:
		return policy.ContentEdit
	}
}

type permissionResponse struct {
	Success bool `json:"success"`
	Data    struct {
		Settings      access.Settings    `json:"settings"`
		AllowAllUsers bool               `json:"allow_all_users"`
		Candidates    []access.Candidate `json:"candidates"`
	} `json:"data"`
}

// @Summary 读取知识库权限与可选授权对象
// @Tags 知识库授权
// @Produce json
// @Param id path string true "知识库 ID"
// @Success 200 {object} permissionResponse
// @Failure 404 {object} map[string]string "知识库不存在或无管理权限"
// @Security Bearer
// @Router /knowledge-bases/{id}/permissions [get]
func getPermissionSettings(store access.PermissionStore) gin.HandlerFunc {
	return permissionSettings(store)
}

// @Summary 使用当前版本更新知识库权限
// @Tags 知识库授权
// @Accept json
// @Produce json
// @Param id path string true "知识库 ID"
// @Param settings body access.Settings true "完整配置及读取时的 revision"
// @Success 200 {object} permissionResponse
// @Failure 400 {object} map[string]string "权限配置无效"
// @Failure 404 {object} map[string]string "知识库不存在或无管理权限"
// @Failure 409 {object} map[string]string "版本冲突，重新读取后再保存"
// @Security Bearer
// @Router /knowledge-bases/{id}/permissions [put]
func permissionSettings(store access.PermissionStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input *access.Settings
		if c.Request.Method == http.MethodPut {
			input = &access.Settings{}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
			if err := c.ShouldBindJSON(input); err != nil {
				c.JSON(400, gin.H{"error": "权限配置格式无效"})
				return
			}
		}
		s, choices, err := store.Configure(c.Request.Context(), c.Param("id"), input)
		var invalid *access.InvalidSettings
		switch {
		case errors.Is(err, access.ErrNotFound), errors.Is(err, access.ErrForbidden):
			c.JSON(404, gin.H{"error": "知识库不存在或无管理权限"})
		case errors.Is(err, access.ErrRevision):
			c.JSON(409, gin.H{"error": err.Error()})
		case errors.As(err, &invalid):
			c.JSON(400, gin.H{"error": err.Error()})
		case err != nil:
			c.JSON(503, gin.H{"error": "暂时无法读写权限配置"})
		default:
			response := permissionResponse{Success: true}
			response.Data.Settings = s
			response.Data.AllowAllUsers = store.AllUsersEnabled(c.Request.Context())
			response.Data.Candidates = choices
			c.JSON(200, response)
		}
	}
}

// @Summary 所有者按用户名查找可添加的成员
// @Tags 知识库授权
// @Produce json
// @Param id path string true "知识库 ID"
// @Param q query string true "用户名片段"
// @Success 200 {object} object{data=[]access.Candidate}
// @Security Bearer
// @Router /knowledge-bases/{id}/permissions/users [get]
func permissionUsers(store access.PermissionStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		rows, err := store.SearchMembers(c.Request.Context(), c.Param("id"), c.Query("q"))
		var invalid *access.InvalidSettings
		switch {
		case errors.Is(err, access.ErrNotFound), errors.Is(err, access.ErrForbidden):
			c.AbortWithStatus(404)
		case errors.As(err, &invalid):
			c.AbortWithStatus(400)
		case err != nil:
			c.AbortWithStatus(503)
		default:
			c.JSON(200, gin.H{"success": true, "data": rows})
		}
	}
}
