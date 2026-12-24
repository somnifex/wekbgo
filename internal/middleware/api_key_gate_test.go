package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestApplicationRoutePolicy(t *testing.T) {
	a := NewAPIKeyRouteAuthorizer()
	app := types.APIKeyScope{ScopeType: types.APIKeyScopeApplication, KeyID: 1, KnowledgeBaseIDs: types.StringArray{"k"}, Capabilities: types.StringArray{"retrieve"}}
	rule := APIKeyRoutePolicy{}.WithCapability(types.APIKeyCapabilityIngest).WithCapability(types.APIKeyCapabilityRetrieve)
	a.Register("GET", "/kb/:id", rule)
	a.Register("GET", "/empty", APIKeyRoutePolicy{})
	require.NoError(t, a.authorize(app, "GET", "/kb/:id"))
	require.Error(t, a.authorize(app, "GET", "/empty"))
	require.Error(t, a.authorize(app, "POST", "/kb/:id"))
	require.Error(t, a.authorize(app, "GET", "/unknown"))
	empty := app
	empty.KnowledgeBaseIDs = nil
	require.Error(t, a.authorize(empty, "GET", "/kb/:id"))
	app.Capabilities = nil
	require.Error(t, a.authorize(app, "GET", "/kb/:id"))
	app.Capabilities = types.StringArray{"retrieve"}
	app.ScopeType = types.APIKeyScopePlatform
	require.Error(t, a.authorize(app, "GET", "/kb/:id"))
}
func TestFileScope(t *testing.T) {
	for _, tc := range []struct {
		target, read bool
		status       int
	}{{false, true, 403}, {true, false, 403}, {true, true, 204}} {
		r := gin.New()
		r.Use(func(c *gin.Context) {
			s := types.APIKeyScope{KeyID: 2}
			if tc.target {
				s.KnowledgeBaseIDs = types.StringArray{"kb"}
			}
			if tc.read {
				s.Capabilities = types.StringArray{"retrieve"}
			}
			c.Request = c.Request.WithContext(types.WithAPIKeyScope(c.Request.Context(), s))
		})
		r.GET("/files", AllowFileServeAPIKey(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/files", nil))
		require.Equal(t, tc.status, w.Code)
	}
}
