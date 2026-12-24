package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type searchKBStub struct {
	interfaces.KnowledgeBaseService
	searched bool
	params   types.SearchParams
	primary  string
}

func (s *searchKBStub) GetKnowledgeBaseByID(_ context.Context, id string) (*types.KnowledgeBase, error) {
	tenant := uint64(1)
	if id == "foreign" {
		tenant = 2
	}
	return &types.KnowledgeBase{ID: id, TenantID: tenant}, nil
}

func (s *searchKBStub) HybridSearch(_ context.Context, id string, params types.SearchParams) ([]*types.SearchResult, error) {
	s.primary, s.params, s.searched = id, params, true
	return []*types.SearchResult{{ID: "chunk", KnowledgeID: "doc"}}, nil
}

func TestKnowledgeSearch(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		status     int
	}{
		{"multi", `{"query":" hello ","knowledge_base_ids":["one","two"],"knowledge_ids":["doc"]}`, 200},
		{"blank", `{"query":"  ","knowledge_base_ids":["one"]}`, 400},
		{"missing scope", `{"query":"hello"}`, 400},
		{"unauthorized second KB", `{"query":"hello","knowledge_base_ids":["one","foreign"]}`, 403},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := &searchKBStub{}
			h := &KnowledgeBaseHandler{service: stub}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			ctx := types.WithCaller(context.Background(), types.Caller{TenantID: 1, UserID: "user"})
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
			require.Len(t, response.Data, 1)
			require.Equal(t, "chunk", response.Data[0].ID)
		})
	}
}

func TestKnowledgeSearchRestrictedKey(t *testing.T) {
	stub := &searchKBStub{}
	h := &KnowledgeBaseHandler{service: stub}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx := types.WithCaller(context.Background(), types.Caller{TenantID: 1})
	ctx = types.WithTenantAPIKeyScope(ctx, types.TenantAPIKeyScope{KeyID: 7, KnowledgeBaseIDs: types.StringArray{"one"}})
	body := `{"query":"hello","knowledge_base_ids":["one","two"]}`
	c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/knowledge-search", strings.NewReader(body))
	h.SearchKnowledge(c)
	require.False(t, stub.searched)
	require.NotEmpty(t, c.Errors)
	err, ok := apperrors.IsAppError(c.Errors.Last().Err)
	require.True(t, ok)
	require.Equal(t, http.StatusForbidden, err.HTTPCode)
}
