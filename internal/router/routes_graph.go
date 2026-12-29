package router

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/handler"
)

// RegisterGraphSearchRoutes is a read-only KB content route, even though the
// query is POSTed. Role, API-key capability and exact KB grant are independent.
func RegisterGraphSearchRoutes(r *gin.RouterGroup, h *handler.GraphSearchHandler, g *rbacGuards) {
	if h == nil {
		return
	}
	graph := g.apiKeyGroup(r.Group("/knowledge-bases/:id/graph"), apiKeyRetrieve(apiKeyPolicy()))
	graph.GET("/overview", g.KBAccessRead("id"), h.Overview)
	graph.POST("/search", g.KBAccessRead("id"), h.Search)
	g.apiKeyRoute(r, http.MethodPost, "/knowledge-bases/:id/graph-search",
		apiKeyRetrieve(apiKeyPolicy()), g.KBAccessRead("id"), h.Search)
}
