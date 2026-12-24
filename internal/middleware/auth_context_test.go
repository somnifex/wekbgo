package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestApplyAuthSessionSetsBothSurfaces(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)
	applyAuthSession(c, authSession{User: &types.User{ID: "u"}, Principal: types.Principal{Type: types.PrincipalWebUser, ID: "u"}, SystemAdmin: true, AuthSource: types.AuthSourceWeb})
	ctx := c.Request.Context()
	require.Equal(t, "u", c.GetString(types.UserIDContextKey.String()))
	require.Equal(t, "u", types.CallerFromContext(ctx).UserID)
	require.True(t, types.IsSystemAdminFromContext(ctx))
	require.Equal(t, types.AuthSourceWeb, types.PrincipalAuthSourceFromContext(ctx))
}
func TestBearerToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		header string
		want   string
		ok     bool
	}{
		{"", "", false},
		{"Basic abc", "", false},
		{"Bearer", "", false},
		{"Bearer abc", "abc", true},
	}
	for _, tc := range cases {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		if tc.header != "" {
			c.Request.Header.Set("Authorization", tc.header)
		}
		got, ok := bearerToken(c)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("bearerToken(%q) = (%q, %v), want (%q, %v)", tc.header, got, ok, tc.want, tc.ok)
		}
	}
}
