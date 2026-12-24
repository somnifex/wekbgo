package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

func TestSearchScopeRows(t *testing.T) {
	kbs := []*types.KnowledgeBase{{ID: "a", Name: "One"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}
	const key = "model|https://private.local|128"
	rows := searchScopeRows(kbs, map[string]string{"a": key, "b": key, "c": "other"})
	require.Len(t, rows, 4)
	require.Equal(t, rows[0]["search_group"], rows[1]["search_group"])
	require.NotEqual(t, rows[0]["search_group"], rows[2]["search_group"])
	require.NotContains(t, rows[3], "search_group")
	require.Equal(t, []policy.Action{policy.SearchExecute}, rows[0]["allowed_actions"])
	require.Equal(t, "One", rows[0]["name"])
	require.NotContains(t, rows[0], "embedding_model_id")
	require.IsType(t, 0, rows[0]["search_group"])
}

type searchScopeService struct {
	interfaces.KnowledgeBaseService
	resolved []string
}

func (s *searchScopeService) ListKnowledgeBases(context.Context) ([]*types.KnowledgeBase, error) {
	return []*types.KnowledgeBase{{ID: "one", Name: "One"}, {ID: "foreign", Name: "Foreign"}}, nil
}
func (s *searchScopeService) ResolveEmbeddingModelKeys(_ context.Context, kbs []*types.KnowledgeBase) map[string]string {
	for _, kb := range kbs {
		s.resolved = append(s.resolved, kb.ID)
	}
	return map[string]string{"one": "model|private|128"}
}
func TestSearchScopeOnlyAuthorizedModels(t *testing.T) {
	service := &searchScopeService{}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequestWithContext(knowledgeRequest(t, "one"), http.MethodGet, "/knowledge-bases?search_scope=true", nil)
	h := &KnowledgeBaseHandler{service: service}
	h.ListKnowledgeBases(c)
	require.Empty(t, c.Errors)
	require.Equal(t, []string{"one"}, service.resolved)
	require.JSONEq(t, `{"success":true,"data":[{"id":"one","name":"One","allowed_actions":["search.execute"],"search_group":1}]}`, w.Body.String())
}
