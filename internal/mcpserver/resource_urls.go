package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/somnifex/wekbgo/internal/application/access/policy"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/somnifex/wekbgo/internal/application/access"
	filesvc "github.com/somnifex/wekbgo/internal/application/service/file"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/storageurl"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

// resourceBindingLookup is the catalog surface the resolver needs: the
// authoritative per-KB check plus the reverse lookup that names candidate KBs.
type resourceBindingLookup interface {
	interfaces.KBResourceLookup
	interfaces.MessageFileBindingLookup
}

// rewriteResourceURLs is the outbound boundary shared by the existing MCP
// kbtools. Like IM, external MCP hosts cannot fetch private storage references.
// Use the common URL rewriter, with an additional per-resource authorization
// gate: a URL mentioned in editable chunk/wiki/answer text is not a grant.
func (s *Server) rewriteResourceURLs(
	ctx context.Context, ep *types.MCPEndpoint, result *mcp.CallToolResult,
) *mcp.CallToolResult {
	if result == nil || result.IsError || s.resourceCatalog == nil {
		return result
	}
	bindings, ok := s.resourceCatalog.(resourceBindingLookup)
	if !ok {
		return result
	}
	resolver := &resourceURLResolver{
		server: s, ctx: ctx, endpoint: ep, bindings: bindings,
		kbs:   make(map[string]*resourceKBScope),
		files: make(map[resourceStorageKey]interfaces.FileService),
	}
	rewriter := storageurl.NewRewriter(resolver, "MCP")
	out := *result
	out.Content = append([]mcp.Content(nil), result.Content...)
	for i, content := range out.Content {
		if text, ok := content.(mcp.TextContent); ok {
			text.Text = rewriter.String(ctx, text.Text)
			out.Content[i] = text
		}
	}
	if result.StructuredContent != nil {
		out.StructuredContent = rewriteStructuredContent(ctx, rewriter, result.StructuredContent)
	}
	return &out
}

// rewriteStructuredContent rewrites a JSON copy of a tool's structured result.
// Agent tools use typed slices/maps (including []askReference and
// []map[string]string), so the wire form is normalized for the rewriter
// without mutating service objects or persisted messages.
func rewriteStructuredContent(ctx context.Context, rewriter *storageurl.Rewriter, value any) any {
	data, err := json.Marshal(value)
	if err != nil {
		logger.Warnf(ctx, "[MCP] structured result left unrewritten: marshal failed: %v", err)
		return value
	}
	if !storageurl.Pattern.Match(data) {
		return value
	}
	var decoded any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber() // Preserve integer IDs/counters without float64 rounding.
	if err := decoder.Decode(&decoded); err != nil {
		logger.Warnf(ctx, "[MCP] structured result left unrewritten: decode failed: %v", err)
		return value
	}
	return rewriter.CopyValue(ctx, decoded)
}

type resourceStorageKey struct {
	backendID string
	provider  string
}

// resourceKBScope is one knowledge base's authorization, resolved at most once
// per tool call. A nil grant records a denial.
type resourceKBScope struct {
	grant *access.KBAccess
	ctx   context.Context
}

type resourceURLResolver struct {
	server   *Server
	ctx      context.Context
	endpoint *types.MCPEndpoint
	bindings resourceBindingLookup
	kbs      map[string]*resourceKBScope
	files    map[resourceStorageKey]interfaces.FileService
}

// ResolveFileService implements storageurl.Resolver. Failure leaves the
// original reference untouched, just as on REST/IM, without failing the answer.
//
// The catalog's reverse lookup names the KBs that bind the reference, so the
// cost is independent of how many KBs the endpoint can reach. Each candidate
// must still pass the endpoint scope, the caller's grant and ResolveKBFile.
func (r *resourceURLResolver) ResolveFileService(reference string) interfaces.FileService {
	for _, kbID := range r.boundKnowledgeBases(reference) {
		scope := r.knowledgeBaseScope(kbID)
		if scope.grant == nil {
			continue
		}
		file, err := access.ResolveKBFile(
			r.ctx, scope.grant, kbID, reference, r.server.resourceCatalog, r.bindings,
		)
		if err != nil {
			logResourceAccessError(r.ctx, "authorize", kbID, err)
			continue
		}
		return r.fileService(scope.ctx, file)
	}
	return nil
}

func (r *resourceURLResolver) boundKnowledgeBases(reference string) []string {
	origins, err := r.bindings.GetMessageFileBindings(r.ctx, reference, "")
	if err != nil {
		logger.Warnf(r.ctx, "[MCP] failed to look up resource bindings: %v", err)
		return nil
	}
	if origins == nil {
		return nil
	}
	return origins.KnowledgeBaseIDs
}

func (r *resourceURLResolver) knowledgeBaseScope(kbID string) *resourceKBScope {
	if scope, ok := r.kbs[kbID]; ok {
		return scope
	}
	scope := &resourceKBScope{}
	r.kbs[kbID] = scope
	if !slices.Contains(r.endpoint.KnowledgeBaseIDs, kbID) {
		return scope
	}
	kb, err := r.server.kbService.GetKnowledgeBaseByIDOnly(r.ctx, kbID)
	if err != nil || kb == nil {
		return scope
	}
	grant, ctx, err := r.server.authorizeKB(access.WithPolicyAction(r.ctx, policy.AssetPreview), kb, types.KBRead)
	if err != nil {
		logResourceAccessError(r.ctx, "resolve grant", kbID, err)
		return scope
	}
	scope.grant, scope.ctx = grant, ctx
	return scope
}

// logResourceAccessError surfaces infrastructure failures; plain denials are
// expected for references the caller may not see and stay quiet.
func logResourceAccessError(ctx context.Context, step, kbID string, err error) {
	if errors.Is(err, access.ErrForbidden) || errors.Is(err, access.ErrNotFound) ||
		errors.Is(err, access.ErrUnauthorized) {
		return
	}
	logger.Warnf(ctx, "[MCP] resource URL %s failed for knowledge base %s: %v", step, kbID, err)
}

func (r *resourceURLResolver) fileService(ctx context.Context, file access.FileAccess) interfaces.FileService {
	backendID, _, _ := types.ParseStorageBackendPath(file.Path)
	if file.StorageBackendID != "" {
		backendID = file.StorageBackendID
	}
	key := resourceStorageKey{backendID, types.ParseProviderScheme(file.Path)}
	fileService := r.files[key]
	if fileService == nil {
		// The backend resolver wraps resource handles with revocable grant links.
		if r.server.storageResolver == nil {
			return nil
		}
		var ok bool
		fileService, _, ok = filesvc.ResolveInstanceFileService(
			ctx, "MCP resource URL", backendID, key.provider, storageurl.LocalStorageBaseDir(),
			r.server.storageResolver,
		)
		if !ok || fileService == nil {
			return nil
		}
		r.files[key] = fileService
	}
	return &resourceURLFileService{FileService: fileService, ctx: ctx}
}

type resourceURLFileService struct {
	interfaces.FileService
	ctx context.Context
}

func (s *resourceURLFileService) GetFileURL(_ context.Context, reference string) (string, error) {
	return s.FileService.GetFileURL(s.ctx, strings.TrimSpace(reference))
}
