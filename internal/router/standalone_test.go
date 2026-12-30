package router

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/docs"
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
	assertSwaggerRoutes(t, paths)
	require.False(t, paths["PUT /api/v1/knowledge-bases/:id/pin"])
	for _, required := range []string{"GET /api/v1/user/favorites", "POST /api/v1/user/favorites", "DELETE /api/v1/user/favorites/:type/:id", "GET /api/v1/knowledge-bases", "GET /api/v1/knowledge-bases/:id/files/download", "GET /api/v1/knowledge-bases/:id/permissions/users", "GET /api/v1/api-keys", "GET /api/v1/system/admin/storage-usage", "POST /api/v1/auth/me/close/verify", "POST /api/v1/auth/me/close"} {
		require.True(t, paths[required], required)
	}
}

// 同时检查未记录的路由、已移除的操作和路径参数名称。
func assertSwaggerRoutes(t *testing.T, paths map[string]bool) {
	t.Helper()
	var spec struct {
		BasePath string `json:"basePath"`
		Paths    map[string]map[string]struct {
			Summary    string `json:"summary"`
			Parameters []struct {
				Name     string
				In       string
				Required bool
			} `json:"parameters"`
			Responses map[string]struct{ Schema json.RawMessage } `json:"responses"`
			Security  []map[string][]string                       `json:"security"`
			Key       *struct {
				Scope string
				AnyOf []string
				AllOf []string
			} `json:"x-api-key"`
		} `json:"paths"`
	}
	require.NoError(t, json.Unmarshal([]byte(docs.SwaggerInfo.ReadDoc()), &spec))
	require.Equal(t, "/api/v1", spec.BasePath)
	param := regexp.MustCompile(`[:*]([a-zA-Z0-9_]+)`)
	registered := map[string]bool{}
	for entry := range paths {
		if strings.Contains(entry, " "+spec.BasePath+"/") {
			registered[param.ReplaceAllString(entry, "{$1}")] = true
		}
	}
	documented := map[string]bool{}
	for path, methods := range spec.Paths {
		for method, op := range methods {
			entry := strings.ToUpper(method) + " " + spec.BasePath + path
			documented[entry] = true
			require.NotEmpty(t, op.Summary, entry)
			require.NotEmpty(t, op.Responses, entry)
			for status, response := range op.Responses {
				if method != "head" && (status == "200" || status == "201") {
					require.NotEmpty(t, response.Schema, entry)
				}
			}
			remaining := path
			for _, p := range op.Parameters {
				if p.In == "path" {
					require.True(t, p.Required, entry)
					placeholder := "{" + p.Name + "}"
					require.Contains(t, remaining, placeholder, entry)
					remaining = strings.ReplaceAll(remaining, placeholder, "")
				}
			}
			require.NotContains(t, remaining, "{", entry)
			acceptsKey := false
			for _, auth := range op.Security {
				if _, ok := auth["ApiKeyAuth"]; ok {
					acceptsKey = true
				}
			}
			require.Equal(t, acceptsKey, op.Key != nil, entry)
			if op.Key != nil {
				require.Contains(t, []string{"application", "platform"}, op.Key.Scope, entry)
				require.True(t, (len(op.Key.AnyOf) > 0) != (len(op.Key.AllOf) > 0), entry)
			}
		}
	}
	require.Equal(t, registered, documented)
}
