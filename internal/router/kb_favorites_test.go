package router

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/application/service"
	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/handler"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestKBFavoritesWebUser(t *testing.T) {
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "favorites.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	for _, statement := range []string{
		"INSERT INTO users(id,username,email,password_hash) VALUES('alice','alice','a@test','x'),('bob','bob','b@test','x')",
		"INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES ('lib','Library','','')",
		"INSERT INTO kb_permissions(kb_id,revision,published) VALUES ('lib',1,true)",
		"INSERT INTO kb_owners(kb_id,user_id) VALUES ('lib','bob')",
		`INSERT INTO kb_user_grants(kb_id,user_id,permissions) VALUES ('lib','alice','["kb.view"]')`,
	} {
		require.NoError(t, db.Exec(statement).Error)
	}
	repo := repository.NewUserResourceFavoriteRepository(db)
	svc := service.NewUserResourceFavoriteService(repo, repository.NewKnowledgeBaseRepository(db))
	router := profileRouter(db)
	RegisterUserFavoriteRoutes(router.Group("/api/v1"), handler.NewUserResourceFavoriteHandler(svc), nil)
	check := func(method, path, body string, key bool, status int) {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/user/favorites"+path, strings.NewReader(body))
		if key {
			req.Header.Set("X-API-Key", "application")
		} else {
			req.Header.Set("Authorization", "Bearer session")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, w.Body.String())
	}
	const body = `{"type":"kb","id":"lib"}`
	check("POST", "", body, true, 403)
	check("GET", "?type=kb", "", true, 403)
	check("DELETE", "/kb/lib", "", true, 403)
	check("POST", "", body, false, 200)
	check("POST", "", body, false, 200)
	list, err := repo.List(t.Context(), "alice", "kb")
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.NoError(t, db.Exec("UPDATE knowledge_bases SET is_temporary=true").Error)
	check("POST", "", body, false, 404)
	require.NoError(t, db.Exec("UPDATE knowledge_bases SET is_temporary=false").Error)
	require.NoError(t, db.Exec("DELETE FROM kb_user_grants WHERE user_id='alice'").Error)
	check("POST", "", body, false, 404)
	check("DELETE", "/kb/lib", "", false, 200)
	check("DELETE", "/kb/lib", "", false, 200)
	ok, err := repo.IsFavorite(t.Context(), "alice", "kb", "lib")
	require.NoError(t, err)
	require.False(t, ok)
}
