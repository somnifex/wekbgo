package router

import (
	"errors"
	"net/http"
	"strings"

	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/gin-gonic/gin"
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
	case strings.HasPrefix(path, "/initialization/"), strings.HasSuffix(path, "/profile/generate"), path == "/knowledge-bases/:id/knowledge" && method == http.MethodDelete:
		return policy.SpaceKeyManage
	case path == "/knowledge/search":
		return policy.AssetView
	case strings.HasSuffix(path, "/duplicate"), strings.HasSuffix(path, "/export"), strings.HasSuffix(path, "/download"), strings.HasSuffix(path, "/batch-download"), path == "/knowledge-bases/copy":
		return policy.AssetDownload
	case strings.HasSuffix(path, "/preview"), strings.HasSuffix(path, "/files"), strings.Contains(path, "/files/"):
		return policy.AssetPreview
	case strings.HasSuffix(path, "/rebuild-index"):
		return policy.IndexRebuild
	case strings.Contains(path, "/shares"), strings.HasSuffix(path, "/activity"):
		return policy.MemberManage
	case strings.HasSuffix(path, "/pin"), path == "/knowledge-bases", strings.HasSuffix(path, "/move-targets"):
		return policy.SpaceView
	case path == "/knowledge-bases/:id":
		if method == http.MethodGet {
			return policy.SpaceView
		}
		return policy.SpaceKeyManage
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
		Settings   access.Settings    `json:"settings"`
		Candidates []access.Candidate `json:"candidates"`
	} `json:"data"`
}

// @Summary 读取知识库权限与可选授权对象
// @Tags 知识库
// @Produce json
// @Security Bearer
// @Param id path string true "知识库 ID"
// @Success 200 {object} permissionResponse
// @Failure 404 {object} map[string]string "知识库不存在或无管理权限"
// @Router /knowledge-bases/{id}/permissions [get]
func getPermissionSettings(store access.PermissionStore) gin.HandlerFunc {
	return permissionSettings(store)
}

// @Summary 使用当前版本更新知识库权限
// @Tags 知识库
// @Accept json
// @Produce json
// @Security Bearer
// @Param id path string true "知识库 ID"
// @Param settings body access.Settings true "完整配置及读取时的 revision"
// @Success 200 {object} permissionResponse
// @Failure 400 {object} map[string]string "权限配置无效"
// @Failure 404 {object} map[string]string "知识库不存在或无管理权限"
// @Failure 409 {object} map[string]string "版本冲突，重新读取后再保存"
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
			response.Data.Candidates = choices
			c.JSON(200, response)
		}
	}
}
