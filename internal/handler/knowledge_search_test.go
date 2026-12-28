package handler

import (
	"context"
	"encoding/json"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type searchKBStub struct {
	interfaces.KnowledgeBaseService
	searched     bool
	params       types.SearchParams
	primary      string
	failedStores []string
}

func (s *searchKBStub) GetKnowledgeBaseByID(_ context.Context, id string) (*types.KnowledgeBase, error) {
	return &types.KnowledgeBase{ID: id}, nil
}

func (s *searchKBStub) HybridSearch(ctx context.Context, id string, params types.SearchParams) ([]*types.SearchResult, error) {
	s.primary, s.params, s.searched = id, params, true
	for _, store := range s.failedStores {
		types.ReportRetrievalStoreFailure(ctx, store)
	}
	return []*types.SearchResult{{ID: "chunk", KnowledgeID: "doc"}}, nil
}

func (s *searchKBStub) HybridSearchWithRerank(ctx context.Context, id string, params types.SearchParams) (*types.RetrievalResult, error) {
	results, err := s.HybridSearch(ctx, id, params)
	return &types.RetrievalResult{Results: results, Meta: types.RetrievalMeta{
		Rerank: &types.RerankDiagnostics{Outcome: types.RerankOutcomeOK, Applied: true},
	}}, err
}

func TestHybridSearchPartialMetadata(t *testing.T) {
	for _, rerank := range []bool{false, true} {
		stub := &searchKBStub{failedStores: []string{"private-a", "private-a", "private-b"}}
		h := &KnowledgeBaseHandler{service: stub}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequestWithContext(knowledgeRequest(t, "one"), http.MethodPost, "/knowledge-search", nil)
		req := types.SearchParams{QueryText: "hello"}
		if rerank {
			req.Rerank = &types.RerankOptions{}
		}
		h.runHybridSearch(c, "one", req)
		require.Empty(t, c.Errors)
		require.Equal(t, http.StatusOK, w.Code)
		require.NotContains(t, w.Body.String(), "private-")
		var response HybridSearchResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		require.Len(t, response.Data, 1)
		require.NotNil(t, response.Meta)
		require.True(t, response.Meta.Partial)
		require.Equal(t, 2, response.Meta.FailedStoreCount)
		require.Equal(t, "store_failure", response.Meta.IncompleteReason)
		require.Equal(t, rerank, response.Meta.Rerank != nil)
	}
}

func TestKnowledgeSearch(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		status     int
	}{
		{"multi", `{"query":" hello ","knowledge_base_ids":["one","two"],"knowledge_ids":["doc"]}`, 200},
		{"blank", `{"query":"  ","knowledge_base_ids":["one"]}`, 400},
		{"missing scope", `{"query":"hello"}`, 400},
		{"unauthorized second KB", `{"query":"hello","knowledge_base_ids":["one","foreign"]}`, 404},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := &searchKBStub{}
			h := &KnowledgeBaseHandler{service: stub}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			ctx := knowledgeRequest(t, "one", "two")
			c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/knowledge-search", strings.NewReader(tt.body))
			h.SearchKnowledge(c)
			if tt.status != 200 {
				require.False(t, stub.searched)
				require.NotEmpty(t, c.Errors)
				err, ok := apperrors.IsAppError(c.Errors.Last().Err)
				require.True(t, ok)
				require.Equal(t, tt.status, err.HTTPCode)
				return
			}
			require.Empty(t, c.Errors)
			require.Equal(t, "one", stub.primary)
			require.Equal(t, "hello", stub.params.QueryText)
			require.Equal(t, []string{"one", "two"}, stub.params.KnowledgeBaseIDs)
			require.Equal(t, []string{"doc"}, stub.params.KnowledgeIDs)
			var response HybridSearchResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
			require.True(t, response.Success)
			require.NotContains(t, w.Body.String(), `"meta"`)
			require.Len(t, response.Data, 1)
			require.Equal(t, "chunk", response.Data[0].ID)
		})
	}
}

func TestKnowledgeSearchRestrictedKey(t *testing.T) {
	stub := &searchKBStub{}
	h := &KnowledgeBaseHandler{service: stub}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx := types.WithCaller(context.Background(), types.Caller{})
	ctx = types.WithAPIKeyScope(ctx, types.APIKeyScope{KeyID: 7, KnowledgeBaseIDs: types.StringArray{"one"}})
	body := `{"query":"hello","knowledge_base_ids":["one","two"]}`
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/knowledge-search", strings.NewReader(body))
	h.SearchKnowledge(c)
	require.False(t, stub.searched)
	require.NotEmpty(t, c.Errors)
	err, ok := apperrors.IsAppError(c.Errors.Last().Err)
	require.True(t, ok)
	require.Equal(t, http.StatusForbidden, err.HTTPCode)
}

func knowledgeRequest(t *testing.T, ids ...string) context.Context {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })
	for _, ddl := range []string{
		"CREATE TABLE kb_permissions(kb_id text primary key, revision int, visibility text, published boolean)",
		"CREATE TABLE kb_owners(kb_id text, user_id text, granted_by text, primary key(kb_id, user_id))",
		"CREATE TABLE kb_user_grants(id text primary key, kb_id text, user_id text, permissions text, starts_at datetime, expires_at datetime)",
		"CREATE TABLE roles(id text primary key, status text, assignable_to_key boolean, deleted_at datetime)",
		"CREATE TABLE role_permissions(role_id text, action text, allowed boolean, delegable boolean)",
		"CREATE TABLE user_roles(id text primary key, user_id text, role_id text, starts_at datetime, expires_at datetime, revoked_at datetime)",
		"CREATE TABLE kb_role_grants(id text primary key, kb_id text, role_id text, mode text, permissions text, starts_at datetime, expires_at datetime)",
	} {
		require.NoError(t, db.Exec(ddl).Error)
	}
	for _, id := range append(ids, "foreign") {
		uid := "user"
		if id == "foreign" {
			uid = "other"
		}
		require.NoError(t, db.Exec("INSERT INTO kb_permissions VALUES(?,1,'restricted',0)", id).Error)
		require.NoError(t, db.Exec("INSERT INTO kb_owners VALUES(?,?,?)", id, uid, uid).Error)
	}
	ctx := types.WithCaller(t.Context(), types.Caller{UserID: "user"})
	ctx = types.WithPrincipal(ctx, types.Principal{Type: types.PrincipalWebUser, ID: "user"})
	return access.WithPolicy(ctx, access.PermissionStore{DB: db}, policy.SearchExecute)
}
