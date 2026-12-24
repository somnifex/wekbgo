package router

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// 直接检查注册表，避免把认证失败误认为旧端点已经移除。
func TestStandaloneRouteSurface(t *testing.T) {
	old := gin.Mode()
	gin.SetMode(gin.TestMode)
	defer gin.SetMode(old)
	t.Setenv("WEKBGO_WEB_DIR", "")
	var params RouterParams
	fields := reflect.ValueOf(&params).Elem()
	for i := 0; i < fields.NumField(); i++ {
		if strings.HasSuffix(fields.Type().Field(i).Name, "Handler") {
			v := fields.Field(i)
			v.Set(reflect.New(v.Type().Elem()))
		}
	}
	paths := map[string]bool{}
	for _, route := range NewRouter(params).Routes() {
		entry := route.Method + " " + route.Path
		paths[entry] = true
		for _, removed := range []string{"tenant", "workspace", "organization", "invitation", "register-by-invite", "/shares", "shared-knowledge-bases", "/leave"} {
			require.NotContains(t, entry, removed)
		}
	}
	for _, required := range []string{"GET /api/v1/knowledge-bases", "GET /api/v1/knowledge-bases/:id/files/download", "GET /api/v1/knowledge-bases/:id/permissions/users", "GET /api/v1/api-keys", "GET /api/v1/system/admin/storage-usage", "POST /api/v1/auth/me/close/verify", "POST /api/v1/auth/me/close"} {
		require.True(t, paths[required], required)
	}
}
