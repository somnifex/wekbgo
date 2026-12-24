package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestSystemAdministratorRequiresWebSessionOrExplicitPlatformPolicy(t *testing.T) {
	for _, tc := range []struct {
		admin, platform, key, registered bool
		status                           int
	}{
		{false, false, false, false, 403}, {true, false, false, false, 204}, {true, false, true, true, 403}, {true, true, true, false, 403}, {false, true, true, true, 204},
	} {
		engine := gin.New()
		gate := NewAPIKeyRouteAuthorizer()
		if tc.registered {
			gate.Register("GET", "/admin", APIKeyRoutePolicy{PlatformOnly: true}.WithCapability(types.APIKeyCapabilitySystemSettingsRead))
		}
		engine.Use(func(c *gin.Context) {
			s := authSession{SystemAdmin: tc.admin, User: &types.User{ID: "u"}, AuthSource: types.AuthSourceWeb, Principal: types.Principal{ID: "u", Type: types.PrincipalWebUser}}
			if tc.key {
				s.APIKeyScope = &types.APIKeyScope{KeyID: 1, Capabilities: types.StringArray{"system_settings_read"}}
				if tc.platform {
					s.APIKeyScope.ScopeType = types.APIKeyScopePlatform
				}
			}
			applyAuthSession(c, s)
		}, gate.Middleware())
		engine.GET("/admin", RequireSystemAdmin(), func(c *gin.Context) { c.Status(http.StatusNoContent) })
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest("GET", "/admin", nil))
		require.Equal(t, tc.status, w.Code, "%+v", tc)
	}
}
