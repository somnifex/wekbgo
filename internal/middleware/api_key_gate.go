package middleware

import (
	stderrors "errors"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/types"
)

var errAPIKeyScopeForbidden = stderrors.New("API key scope forbidden")

// APIKeyRoutePolicy declares how an X-API-Key caller may use a single route.
//
// API keys use explicit route policies, independent of the user role.
// APIKeyGate denies access by default when a route has no policy.
type APIKeyRoutePolicy struct {
	RequireAll   bool
	PlatformOnly bool
	Capabilities []types.APIKeyCapability
}

// WithCapability returns a copy of the policy that additionally admits keys
// carrying capability c. Multiple calls accumulate (any-of semantics);
// duplicates are ignored.
func (p APIKeyRoutePolicy) WithCapability(c types.APIKeyCapability) APIKeyRoutePolicy {
	for _, existing := range p.Capabilities {
		if existing == c {
			return p
		}
	}
	// Copy the slice so mutating the returned policy never aliases the
	// receiver's backing array.
	next := make([]types.APIKeyCapability, len(p.Capabilities), len(p.Capabilities)+1)
	copy(next, p.Capabilities)
	p.Capabilities = append(next, c)
	return p
}

// APIKeyRouteAuthorizer is the registry of per-route API-key policies. It is
// populated at router-construction time (single-threaded) and only read at
// request time, so it needs no locking.
type APIKeyRouteAuthorizer struct {
	// policies is keyed by HTTP method, then by the gin full-path
	// template (e.g. "/api/v1/knowledge-bases/:id/knowledge/file").
	policies map[string]map[string]APIKeyRoutePolicy
}

// NewAPIKeyRouteAuthorizer returns an empty authorizer.
func NewAPIKeyRouteAuthorizer() *APIKeyRouteAuthorizer {
	return &APIKeyRouteAuthorizer{policies: map[string]map[string]APIKeyRoutePolicy{}}
}

// Register records the API-key policy for (method, fullPath). fullPath MUST be
// the same string gin reports via c.FullPath() for the route, otherwise the
// gate lookup will miss and the route will be denied for API keys. Router-side
// helpers build fullPath from the group's BasePath so the two stay in sync.
func (a *APIKeyRouteAuthorizer) Register(method, fullPath string, policy APIKeyRoutePolicy) {
	method = strings.ToUpper(strings.TrimSpace(method))
	fullPath = normalizeRoutePath(fullPath)
	if a.policies[method] == nil {
		a.policies[method] = map[string]APIKeyRoutePolicy{}
	}
	a.policies[method][fullPath] = policy
}

// Lookup returns the policy for (method, fullPath) if one was declared.
func (a *APIKeyRouteAuthorizer) Lookup(method, fullPath string) (APIKeyRoutePolicy, bool) {
	byPath, ok := a.policies[strings.ToUpper(method)]
	if !ok {
		return APIKeyRoutePolicy{}, false
	}
	policy, ok := byPath[normalizeRoutePath(fullPath)]
	return policy, ok
}

// RegisteredRoutes returns every (method, fullPath) pair the authorizer knows
// about. Used by the router startup self-check to detect stale path templates.
func (a *APIKeyRouteAuthorizer) RegisteredRoutes() map[string][]string {
	out := make(map[string][]string, len(a.policies))
	for method, byPath := range a.policies {
		paths := make([]string, 0, len(byPath))
		for path := range byPath {
			paths = append(paths, path)
		}
		out[method] = paths
	}
	return out
}

// Middleware returns the gate middleware. It runs as the first handler on the
// authenticated API group, after routing (so c.FullPath() is populated). JWT
// principals pass straight through; API-key principals are authorized purely
// from the declared policy table.
func (a *APIKeyRouteAuthorizer) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		scope, ok := types.APIKeyScopeFromContext(c.Request.Context())
		if !ok {
			c.Next()
			return
		}
		if err := a.authorize(scope, c.Request.Method, c.FullPath()); err != nil {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": "Forbidden: API key scope does not allow this operation",
			})
			return
		}
		c.Next()
	}
}

// authorize applies the declared policy to an API-key scope. Absent policy =>
// default deny.
func (a *APIKeyRouteAuthorizer) authorize(scope types.APIKeyScope, method, fullPath string) error {
	policy, ok := a.Lookup(method, fullPath)
	if !ok {
		return errAPIKeyScopeForbidden
	}
	allowsEmptyKB := scope.HasCapability(types.APIKeyCapabilityManageIAM) && slices.Contains(policy.Capabilities, types.APIKeyCapabilityManageIAM)
	if policy.PlatformOnly != scope.IsPlatform() || (!scope.IsPlatform() && (scope.ScopeType != types.APIKeyScopeApplication || (len(scope.KnowledgeBaseIDs) == 0 && !allowsEmptyKB))) {
		return errAPIKeyScopeForbidden
	}
	if policy.PlatformOnly && len(policy.Capabilities) == 0 {
		return errAPIKeyScopeForbidden
	}
	if policy.RequireAll && len(policy.Capabilities) > 0 {
		for _, cap := range policy.Capabilities {
			if !scope.HasCapability(cap) {
				return errAPIKeyScopeForbidden
			}
		}
		return nil
	}
	for _, cap := range policy.Capabilities {
		if cap != "" && scope.HasCapability(cap) {
			return nil
		}
	}
	return errAPIKeyScopeForbidden
}

// DenyAPIKeyPrincipal rejects API keys and lets other requests continue.
// Use it on session-only routes outside the API-key gate. RequireSystemAdmin
// assumes the gate already checked platform keys against the route policy.
func DenyAPIKeyPrincipal() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := types.APIKeyScopeFromContext(c.Request.Context()); ok {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": "Forbidden: API keys cannot access this endpoint",
			})
			return
		}
		c.Next()
	}
}
func AllowFileServeAPIKey() gin.HandlerFunc {
	return func(c *gin.Context) {
		scope, ok := types.APIKeyScopeFromContext(c.Request.Context())
		if !ok {
			c.Next()
			return
		}
		if !scope.IsPlatform() && len(scope.KnowledgeBaseIDs) > 0 && scope.HasCapability(types.APIKeyCapabilityRetrieve) {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"error": "Forbidden: API key scope does not allow this operation",
		})
	}
}

// normalizeRoutePath collapses duplicate slashes and trims a trailing slash so
// helper-built paths (BasePath()+rel) match gin's c.FullPath() exactly.
func normalizeRoutePath(p string) string {
	if p == "" {
		return ""
	}
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	if len(p) > 1 {
		p = strings.TrimSuffix(p, "/")
	}
	return p
}
