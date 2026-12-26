package router

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/access"
	filesvc "github.com/somnifex/wekbgo/internal/application/service/file"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/filetransport"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/middleware"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	secutils "github.com/somnifex/wekbgo/internal/utils"
)

// getRouteRegistrar is the minimal registration surface serveFiles* needs;
// both *gin.Engine and *gin.RouterGroup satisfy it, which keeps the file
// routes testable without building a full engine.
type getRouteRegistrar interface {
	GET(string, ...gin.HandlerFunc) gin.IRoutes
}

// localStorageBaseDir resolves LOCAL_STORAGE_BASE_DIR with the container
// default.
func localStorageBaseDir() string {
	baseDir := strings.TrimSpace(os.Getenv("LOCAL_STORAGE_BASE_DIR"))
	if baseDir == "" {
		baseDir = "/data/files"
	}
	return baseDir
}

// localStorageAbsDir is localStorageBaseDir made absolute — the form the
// storage resolvers expect.
func localStorageAbsDir() string {
	absDir, _ := filepath.Abs(localStorageBaseDir())
	return absDir
}

// parseStorageTarget splits a stored file path into its optional storage
// backend ID and provider scheme (e.g. "backend://3/local://7/x.png" ->
// ("3", "local"); "cos://7/x.png" -> ("", "cos")).
func parseStorageTarget(filePath string) (backendID, provider string) {
	backendID, providerPath, scoped := types.ParseStorageBackendPath(filePath)
	if !scoped {
		providerPath = filePath
	}
	return backendID, types.ParseProviderScheme(providerPath)
}

// requireFilePathQuery validates the file_path query parameter every proxy
// route accepts. On failure the 400 response has been written and ok=false.
func requireFilePathQuery(c *gin.Context) (string, bool) {
	filePath := strings.TrimSpace(c.Query("file_path"))
	if filePath == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing required parameter: file_path"})
		return "", false
	}
	if strings.Contains(filePath, "..") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid file path"})
		return "", false
	}
	return filePath, true
}

func resolveCatalogResource(
	c *gin.Context,
	catalog interfaces.ResourceCatalog,
	filePath string,

) (resolved string, isResource, ok bool) {
	if catalog == nil {
		return filePath, false, true
	}
	resolvedPath, resource, err := catalog.ResolvePath(c.Request.Context(), filePath)
	if err != nil {
		c.Status(http.StatusNotFound)
		return "", false, false
	}
	if resource == nil {
		return filePath, false, true
	}
	path, err := resource.StoragePath()
	if err != nil || resolvedPath != resource.PhysicalPath {
		c.Status(http.StatusNotFound)
		return "", false, false
	}
	return path, true, true
}

// resolveFileService picks the service bound to the storage instance.
func resolveFileService(
	ctx context.Context,
	backendID, provider, absDir string,
	storageResolver interfaces.StorageBackendResolver,
) (interfaces.FileService, string, error) {
	if storageResolver == nil || strings.TrimSpace(backendID) == "" {
		return nil, "", fmt.Errorf("storage instance resolver is unavailable")
	}
	svc, name, err := storageResolver.ResolveFileService(ctx, backendID, provider, absDir)
	if err == nil && svc == nil {
		return nil, "", fmt.Errorf("存储实例未返回文件服务")
	}
	return svc, name, err
}

// streamStoredFile writes the shared success response of every file proxy:
// safe content type, nosniff, disposition for non-inline types, the route's
// cache policy, then the body (skipped for HEAD). Closes reader.
func streamStoredFile(c *gin.Context, reader io.ReadCloser, contentType string, inline bool, cacheControl, logTag string, fileNames ...string) {
	name := ""
	if len(fileNames) > 0 {
		name = fileNames[0]
	}
	if err := filetransport.Serve(c.Writer, c.Request, reader, filetransport.Options{
		Filename: name, Download: !inline, ContentType: contentType, CacheControl: cacheControl,
	}); err != nil {
		logger.Warnf(c.Request.Context(), "[Router] %s write response failed: %v", logTag, err)
	}
}

func checkStoredFile(c *gin.Context, path string) bool {
	if !access.AllowStoredFile(c.Request.Context(), path) {
		c.Status(http.StatusNotFound)
		return false
	}
	return true
}

func newFileServeHandler(
	storageResolver interfaces.StorageBackendResolver,
	resourceCatalogs ...interfaces.ResourceCatalog,
) gin.HandlerFunc {
	resourceCatalog := firstResourceCatalog(resourceCatalogs)
	absDir := localStorageAbsDir()
	if info, err := os.Stat(absDir); err != nil || !info.IsDir() {
		if err := os.MkdirAll(absDir, 0o755); err != nil {
			logger.Warnf(context.Background(), "[Router] Cannot create local storage dir %s: %v", absDir, err)
		}
	}

	return func(c *gin.Context) {
		filePath, ok := requireFilePathQuery(c)
		if !ok {
			return
		}

		filePath, resourceResolved, ok := resolveCatalogResource(c, resourceCatalog, filePath)
		if !ok {
			return
		}

		if !resourceResolved {
			if err := secutils.ValidateKBScopedStoragePath(filePath); err != nil {
				logger.Warnf(c.Request.Context(),
					"[Router] /files denied invalid path: file_path=%q err=%v",
					filePath, err)
				c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: file path not accessible"})
				return
			}
		}

		if !checkStoredFile(c, filePath) {
			return
		}
		backendID, provider := parseStorageTarget(filePath)
		fileSvc, resolvedProvider, ok := filesvc.ResolveInstanceFileService(
			c.Request.Context(), "/files", backendID, provider, absDir, storageResolver)
		if !ok {
			c.Status(http.StatusBadRequest)
			return
		}

		reader, err := fileSvc.GetFile(c.Request.Context(), filePath)
		if err != nil {
			logger.Warnf(c.Request.Context(), "[Router] /files get file failed: provider=%s path=%q err=%v",
				resolvedProvider, filePath, err)
			c.Status(http.StatusNotFound)
			return
		}

		contentType, inline := secutils.SafeContentTypeByFilename(filePath)
		streamStoredFile(c, reader, contentType, inline, "private, no-store", "/files", filePath)
	}
}

func serveFilesWithResources(
	r getRouteRegistrar,
	storageResolver interfaces.StorageBackendResolver,
	resourceCatalog interfaces.ResourceCatalog,
) {
	logger.Infof(context.Background(), "[Router] Serving files from /files")
	r.GET(
		"/files",
		middleware.AllowFileServeAPIKey(),
		newFileServeHandler(storageResolver, resourceCatalog),
	)
}

// serveResourceGrants exposes short, revocable capability URLs for clients
// such as IM platforms that cannot attach a WeKBGo bearer/embed token.
func serveResourceGrants(
	r *gin.Engine,
	resourceCatalog interfaces.ResourceCatalog,

	storageResolver interfaces.StorageBackendResolver,
) {
	if resourceCatalog == nil {
		return
	}
	handler := func(c *gin.Context) {
		ctx := c.Request.Context()
		resource, err := resourceCatalog.ResolveAccessGrant(ctx, c.Param("token"))
		if err != nil || resource == nil {
			c.Status(http.StatusNotFound)
			return
		}
		path, err := resource.StoragePath()
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		if !access.HasActiveFileBinding(ctx, path) {
			c.Status(http.StatusNotFound)
			return
		}

		if storageResolver == nil {
			c.Status(http.StatusNotFound)
			return
		}
		fileSvc, _, err := storageResolver.ResolveFileService(
			ctx, resource.StorageBackendID, resource.Provider, localStorageBaseDir())
		if err != nil || fileSvc == nil {
			logger.Warnf(ctx, "[Router] resource grant storage resolution failed: resource_id=%s err=%v", resource.ID, err)
			c.Status(http.StatusNotFound)
			return
		}
		reader, err := fileSvc.GetFile(ctx, path)
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}

		fileName := resource.OriginalName
		if fileName == "" {
			fileName = resource.PhysicalPath
		}
		contentType, inline := secutils.SafeContentTypeByFilename(fileName)
		streamStoredFile(c, reader, contentType, inline, "private, no-store",
			"resource grant (resource_id="+resource.ID+")", fileName)
	}
	r.GET("/r/:token", handler)
	r.HEAD("/r/:token", handler)
}

// @Summary 预览知识库文件
// @Tags 文件访问
// @Description 需要 asset.preview。使用接口返回的资源引用，按查询参数编码一次。
// @Produce application/octet-stream
// @Param id path string true "知识库 ID"
// @Param file_path query string true "与当前库绑定的文件引用"
// @Success 200 {file} file "文件流，类型见 Content-Type"
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["retrieve"]}
// @Router /knowledge-bases/{id}/files [get]

// @Summary 下载知识库文件
// @Tags 文件访问
// @Description 需要 asset.download。使用接口返回的资源引用，按查询参数编码一次。
// @Produce application/octet-stream
// @Param id path string true "知识库 ID"
// @Param file_path query string true "与当前库绑定的文件引用"
// @Success 200 {file} file "文件流，类型见 Content-Type"
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"application","anyOf":["retrieve"]}
// @Router /knowledge-bases/{id}/files/download [get]
func serveKBScopedFiles(
	r *gin.RouterGroup,
	g *rbacGuards,

	storageResolver interfaces.StorageBackendResolver,
	resourceCatalogs ...interfaces.ResourceCatalog,
) {
	// The permission middleware maps these paths to asset.preview and
	// asset.download respectively. Both require a live file binding to this KB.
	stream := newKBScopedFileServeHandlerWithResources(storageResolver, firstResourceCatalog(resourceCatalogs))
	for _, path := range []string{"/knowledge-bases/:id/files", "/knowledge-bases/:id/files/download"} {
		g.apiKeyRoute(r, http.MethodGet, path, apiKeyRetrieve(apiKeyPolicy()),
			middleware.AllowFileServeAPIKey(), g.KBAccessRead("id"), stream)
	}
}

func firstResourceCatalog(catalogs []interfaces.ResourceCatalog) interfaces.ResourceCatalog {
	if len(catalogs) == 0 {
		return nil
	}
	return catalogs[0]
}

func newKBScopedFileServeHandlerWithResources(

	storageResolver interfaces.StorageBackendResolver,
	resourceCatalog interfaces.ResourceCatalog,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		reference, ok := requireFilePathQuery(c)
		if !ok {
			return
		}
		grant, _ := middleware.KBAccessFromContext(c)
		bindings, _ := resourceCatalog.(interfaces.KBResourceLookup)
		file, err := access.ResolveKBFile(
			c.Request.Context(),
			grant,
			c.Param("id"),
			reference,
			resourceCatalog,
			bindings,
		)
		if fileAccessError(c, err) {
			return
		}
		serveAuthorizedFile(c, file, storageResolver, "KB files")
	}
}

func serveAuthorizedFile(c *gin.Context, file access.FileAccess,
	resolver interfaces.StorageBackendResolver, tag string,
) {
	ctx := c.Request.Context()
	backendID, provider := parseStorageTarget(file.Path)
	if file.StorageBackendID != "" {
		backendID = file.StorageBackendID
	}
	svc, _, ok := filesvc.ResolveInstanceFileService(
		ctx,
		tag,
		backendID,
		provider,
		localStorageAbsDir(),
		resolver,
	)
	if !ok {
		c.Status(http.StatusBadRequest)
		return
	}
	reader, err := svc.GetFile(ctx, file.Path)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	if err := filetransport.Serve(c.Writer, c.Request, reader, filetransport.Options{
		Filename: file.Filename, CacheControl: "private, no-store",
		Download: strings.HasSuffix(c.FullPath(), "/download"),
	}); err != nil {
		logger.Warnf(ctx, "%s stream failed: %v", tag, err)
	}
}

func fileAccessError(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, access.ErrNotFound):
		c.Status(http.StatusNotFound)
	case errors.Is(err, access.ErrUnauthorized):
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
	case errors.Is(err, access.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: file not accessible from this resource"})
	default:
		if app, ok := apperrors.IsAppError(err); ok {
			c.JSON(app.HTTPCode, gin.H{"error": app.Message})
		} else {
			logger.Warnf(c.Request.Context(), "file authorization failed: %v", err)
			c.Status(http.StatusServiceUnavailable)
		}
	}
	return true
}

// @Summary 读取已有签名链接指向的文件
// @Tags 文件访问
// @Description 整体使用服务端返回的短效 URL。文件仍需有效绑定。
// @Produce application/octet-stream
// @Param file_path query string true "签名链接中的文件引用"
// @Param expires query string true "签名链接中的到期时间"
// @Param sig query string true "签名链接中的签名"
// @Success 200 {file} file "文件流"
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string "链接无效或已过期"
// @Failure 404 "文件不可用"
// @Router /files/presigned [get]

// @Summary 获取签名文件的响应头
// @Tags 文件访问
// @Param file_path query string true "签名链接中的文件引用"
// @Param expires query string true "签名链接中的到期时间"
// @Param sig query string true "签名链接中的签名"
// @Success 200 "返回文件响应头，无响应体"
// @Failure 400 "参数无效"
// @Failure 403 "链接无效或已过期"
// @Failure 404 "文件不可用"
// @Router /files/presigned [head]
func servePresignedFiles(r *gin.Engine, storageResolver interfaces.StorageBackendResolver) {
	handler := presignedFileHandler(localStorageAbsDir(), storageResolver)
	r.GET("/api/v1/files/presigned", handler)
	r.HEAD("/api/v1/files/presigned", handler)
}

// presignedFileHandler returns the shared Gin handler used by both GET and HEAD.
// For HEAD requests it returns the same status + headers but does not stream
// the body — this is enough for IM platforms to validate the URL while saving
// us a full read of the backing object.
func presignedFileHandler(absDir string, resolvers ...interfaces.StorageBackendResolver) gin.HandlerFunc {
	var storageResolver interfaces.StorageBackendResolver
	if len(resolvers) > 0 {
		storageResolver = resolvers[0]
	}
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		clientIP := c.ClientIP()
		userAgent := c.Request.UserAgent()

		filePath := strings.TrimSpace(c.Query("file_path"))
		expiresStr := strings.TrimSpace(c.Query("expires"))
		sig := strings.TrimSpace(c.Query("sig"))

		if filePath == "" || expiresStr == "" || sig == "" {
			logger.Warnf(ctx, "[Router] /files/presigned missing params: client_ip=%s ua=%q file_path=%q expires=%q has_sig=%v",
				clientIP, userAgent, filePath, expiresStr, sig != "")
			c.JSON(http.StatusBadRequest, gin.H{"error": "missing required parameters"})
			return
		}
		if strings.Contains(filePath, "..") {
			logger.Warnf(ctx, "[Router] /files/presigned rejected path traversal: client_ip=%s file_path=%q", clientIP, filePath)
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid file path"})
			return
		}

		// Verify HMAC signature and expiry. Logged at Warn because every 403
		// here is a signal worth investigating: either the URL was tampered
		// with, the IM platform cached an expired URL, or SYSTEM_AES_KEY was
		// rotated without invalidating in-flight links.
		if !secutils.VerifyFileURLSig(filePath, expiresStr, sig) {
			logger.Warnf(ctx, "[Router] /files/presigned sig invalid or expired: client_ip=%s ua=%q file_path=%q expires=%s",
				clientIP, userAgent, filePath, expiresStr)
			c.JSON(http.StatusForbidden, gin.H{"error": "invalid or expired signature"})
			return
		}

		if !access.HasActiveFileBinding(ctx, filePath) {
			c.Status(http.StatusNotFound)
			return
		}

		backendID, provider := parseStorageTarget(filePath)
		fileSvc, resolvedProvider, err := resolveFileService(ctx, backendID, provider, absDir, storageResolver)
		if err != nil {
			logger.Warnf(ctx, "[Router] /files/presigned resolve file service failed: client_ip=%s provider=%s err=%v",
				clientIP, provider, err)
			c.Status(http.StatusBadRequest)
			return
		}

		// HEAD short-circuits the body read inside streamStoredFile. We still
		// need to confirm the object exists via GetFile: skipping it entirely
		// for HEAD would risk reporting 200 for a signed URL that no longer
		// points at a real object, making subsequent GETs from the same client
		// mysteriously fail.
		reader, err := fileSvc.GetFile(ctx, filePath)
		if err != nil {
			logger.Warnf(ctx, "[Router] /files/presigned get file failed: client_ip=%s provider=%s path=%q err=%v",
				clientIP, resolvedProvider, filePath, err)
			c.Status(http.StatusNotFound)
			return
		}

		contentType, inline := secutils.SafeContentTypeByFilename(filePath)
		streamStoredFile(c, reader, contentType, inline, "private, no-store", "/files/presigned")
	}
}

// @Summary 查询文件预览地址
// @Tags 文件访问
// @Description 仅限用户登录会话。rewritten 为 false 时检查存储配置和外部访问地址。
// @Produce json
// @Param file_path query string true "当前用户可访问的文件引用"
// @Success 200 {object} filePreviewResponse
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 500 {object} map[string]string
// @Security Bearer
// @Router /files/presigned-preview [get]
func servePresignedPreview(
	r getRouteRegistrar,
	storageResolver interfaces.StorageBackendResolver,
	resourceCatalog interfaces.ResourceCatalog,
) {
	absDir := localStorageAbsDir()

	// This route is registered on the engine root, NOT the /api/v1 group,
	// so the APIKeyGate never runs for it. RequireRole short-circuits
	// API-key principals (deferring to that absent gate), which would let
	// any valid key past the Admin check. Deny API keys explicitly first.
	r.GET("/api/v1/files/presigned-preview",
		middleware.DenyAPIKeyPrincipal(),
		func(c *gin.Context) {
			ctx := c.Request.Context()
			filePath, ok := requireFilePathQuery(c)
			if !ok {
				return
			}

			// Sign the original reference so a resource keeps its /r/ grant
			// form; the resolved physical path is only used for the check.
			physical, resourceResolved, ok := resolveCatalogResource(c, resourceCatalog, filePath)
			if !ok {
				return
			}
			if !checkStoredFile(c, physical) {
				return
			}
			if !resourceResolved {
				if err := secutils.ValidateKBScopedStoragePath(filePath); err != nil {
					c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: file path not accessible"})
					return
				}
			}

			backendID, provider := parseStorageTarget(physical)
			fileSvc, resolvedProvider, err := resolveFileService(ctx, backendID, provider, absDir, storageResolver)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{
					"error":    err.Error(),
					"provider": provider,
					"hint":     "storage config is missing or incomplete for this provider",
				})
				return
			}

			httpURL, err := fileSvc.GetFileURL(ctx, filePath)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{
					"error":    err.Error(),
					"provider": resolvedProvider,
					"hint":     "GetFileURL failed; for local storage this usually means APP_EXTERNAL_URL is unset",
				})
				return
			}

			// Detect the "no-op" case where local storage falls back to the
			// provider:// path because APP_EXTERNAL_URL is missing. Surfacing
			// this explicitly is the whole point of the endpoint.
			rewritten := httpURL != filePath
			hint := ""
			if !rewritten {
				hint = "URL unchanged; for local storage set APP_EXTERNAL_URL to enable presigned HTTP URLs"
			}

			c.JSON(http.StatusOK, gin.H{
				"file_path": filePath,
				"provider":  resolvedProvider,
				"url":       httpURL,
				"rewritten": rewritten,
				"hint":      hint,
			})
		})
}

type filePreviewResponse struct {
	FilePath  string `json:"file_path"`
	Provider  string `json:"provider"`
	URL       string `json:"url"`
	Rewritten bool   `json:"rewritten"`
	Hint      string `json:"hint"`
}
