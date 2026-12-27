package router

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/service"
	"github.com/somnifex/wekbgo/internal/handler"
	"github.com/somnifex/wekbgo/internal/middleware"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type profileUsers struct{ interfaces.UserService }
type profileKeys struct{ interfaces.APIKeyService }

func (profileUsers) ValidateToken(context.Context, string) (*types.User, error) {
	return &types.User{ID: "alice", IsActive: true}, nil
}

func (profileKeys) AuthenticateAPIKey(context.Context, string) (*types.APIKey, error) {
	return &types.APIKey{ID: 1, AuthorizationStatus: types.CredentialRoleBound, Capabilities: types.StringArray{string(types.APIKeyCapabilityManageIAM)}}, nil
}

func profileRouter(db *gorm.DB) *gin.Engine {
	r := gin.New()
	g := newRBACGuards(nil, nil, nil)
	r.Use(middleware.ErrorHandler(), permissionContext(access.PermissionStore{DB: db}),
		middleware.Auth(profileUsers{}, profileKeys{}, nil), g.apiKeyAuthorizer.Middleware())
	RegisterIAMRoutes(r.Group("/api/v1"), handler.NewIAMHandler(db, service.NewIAMService(db, nil), nil), nil, g)
	return r
}

func TestMyAccessWebOnly(t *testing.T) {
	router := profileRouter(nil)
	for _, path := range []string{"/api/v1/me/access-summary", "/api/v1/me/knowledge-base-permissions"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusUnauthorized, w.Code)
		req.Header.Set("X-API-Key", "application")
		w = httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusForbidden, w.Code)
	}
	for _, q := range []string{"page=0", "page_size=101", "level=invalid", "source=invalid", "source=direct&role_id=r"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me/knowledge-base-permissions?"+q, nil)
		req.Header.Set("Authorization", "Bearer session")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusBadRequest, w.Code, q)
	}
}

func TestMyAccessPostgres(t *testing.T) {
	dsn := os.Getenv("WEKBGO_SCHEMA_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL database initialized with schema.sql")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	// Keep all fixture writes on session-local copies of the production tables.
	for _, table := range []string{"knowledge_bases", "kb_owners", "kb_permissions", "roles", "user_roles", "role_permissions", "kb_role_grants", "kb_user_grants"} {
		require.NoError(t, db.Exec("CREATE TEMP TABLE "+table+" (LIKE public."+table+" INCLUDING DEFAULTS)").Error)
	}
	for _, stmt := range []string{
		`INSERT INTO pg_temp.knowledge_bases(id,name,embedding_model_id,summary_model_id) SELECT n::text,'Library '||n,'','' FROM generate_series(1,250) n`,
		`INSERT INTO pg_temp.kb_permissions(kb_id,revision) SELECT id,1 FROM knowledge_bases`,
		`INSERT INTO pg_temp.kb_owners(kb_id,user_id) SELECT id,'bob' FROM knowledge_bases`,
		`INSERT INTO pg_temp.roles(id,code,name,kind) VALUES ('r','reader','Reader','business')`,
		`INSERT INTO pg_temp.user_roles(user_id,role_id) VALUES ('alice','r')`,
		`INSERT INTO pg_temp.role_permissions(role_id,action) VALUES ('r','kb.view'),('r','content.view')`,
		`INSERT INTO pg_temp.kb_role_grants(kb_id,role_id,mode,permissions) SELECT id,'r','restricted','["kb.view","content.view"]' FROM knowledge_bases`,
		`INSERT INTO pg_temp.kb_user_grants(kb_id,user_id,permissions) VALUES ('4','alice','["content.edit"]')`,
	} {
		require.NoError(t, db.Exec(stmt).Error)
	}
	queries := 0
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register("count_profile_queries", func(*gorm.DB) { queries++ }))
	router := profileRouter(db)
	get := func(path string) interfaces.MyKBPage {
		t.Helper()
		queries = 0
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me/"+path, nil)
		req.Header.Set("Authorization", "Bearer session")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		require.LessOrEqual(t, queries, 5)
		var result struct {
			Data interfaces.MyKBPage `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		return result.Data
	}
	summary := get("access-summary")
	require.Equal(t, 250, summary.Stats["total"])
	require.Len(t, summary.Roles, 1)
	require.Equal(t, 250, summary.Roles[0].KnowledgeBaseCount)
	require.Nil(t, summary.Items)
	page := get("knowledge-base-permissions")
	require.Len(t, page.Items, 20)
	require.Equal(t, 1, page.Page)
	require.Len(t, get("knowledge-base-permissions?page=13").Items, 10)
	filtered := get("knowledge-base-permissions?level=write&role_id=r")
	require.Equal(t, summary.Stats, filtered.Stats)
	require.Equal(t, 1, filtered.Total)
	require.Len(t, filtered.Items, 1)
	require.Len(t, filtered.Items[0].Sources, 2)
	require.NoError(t, db.Exec("UPDATE pg_temp.roles SET status='disabled'").Error)
	require.Zero(t, get("access-summary").Stats["total"])
}
