package router

import (
	"context"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/handler"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestModelCatalogAccess(t *testing.T) {
	t.Chdir("../..")
	want, err := os.ReadFile("config/templates/models.json")
	require.NoError(t, err)
	engine := gin.New()
	guards := newRBACGuards(nil, nil, nil)
	engine.Use(guards.ensureAPIKeyAuthorizer().Middleware())
	RegisterSystemAdminRoutes(engine.Group("/api/v1"), new(handler.SystemHandler), new(handler.AuditLogHandler), guards)
	web := types.WithPrincipalAuthSource(context.Background(), types.AuthSourceWeb)
	admin := context.WithValue(web, types.SystemAdminContextKey, true)
	key := types.WithAPIKeyScope(admin, types.APIKeyScope{KeyID: 1, ScopeType: types.APIKeyScopePlatform, Capabilities: types.StringArray{"system_settings_manage", "system_settings_read"}})
	const root = "/api/v1/system/admin/model-catalog"
	for _, route := range []struct{ method, path string }{{"GET", root}, {"GET", root + "/template"}, {"POST", root + "/preview"}, {"PUT", root}} {
		for _, ctx := range []context.Context{web, key} {
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, httptest.NewRequestWithContext(ctx, route.method, route.path, nil))
			require.Equal(t, 403, w.Code, route.path)
		}
	}
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequestWithContext(admin, "GET", root+"/template", nil))
	require.Equal(t, 200, w.Code)
	require.Equal(t, want, w.Body.Bytes())
	require.Contains(t, w.Header().Get("Content-Disposition"), "models.json")
	require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
}
