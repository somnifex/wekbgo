package router

import (
	"net/http"

	"github.com/somnifex/wekbgo/internal/handler"
	"github.com/gin-gonic/gin"
)

// RegisterUserFavoriteRoutes wires the per-user starred-resource endpoints.
func RegisterUserFavoriteRoutes(r *gin.RouterGroup, h *handler.UserResourceFavoriteHandler, g *rbacGuards) {
	favs := r.Group("/user/favorites")
	{
		favs.GET("", g.Viewer(), h.ListFavorites)
		favs.POST("", g.Viewer(), h.AddFavorite)
		favs.DELETE("/:type/:id", g.Viewer(), h.RemoveFavorite)
	}
}

// RegisterOrganizationRoutes registers organization and knowledge base sharing routes.
func RegisterOrganizationRoutes(r *gin.RouterGroup, orgHandler *handler.OrganizationHandler, g *rbacGuards) {
	orgs := g.apiKeyGroup(r.Group("/organizations"), apiKeyManageSpaces(apiKeyFullAccess()))
	{
		orgs.POST("", g.Admin(), orgHandler.CreateOrganization)
		orgs.GET("", g.Viewer(), orgHandler.ListMyOrganizations)
		orgs.GET("/preview/:code", g.Viewer(), orgHandler.PreviewByInviteCode)
		orgs.POST("/join", g.Admin(), orgHandler.JoinByInviteCode)
		orgs.POST("/join-request", g.Admin(), orgHandler.SubmitJoinRequest)
		orgs.GET("/search", g.Viewer(), orgHandler.SearchOrganizations)
		orgs.POST("/join-by-id", g.Admin(), orgHandler.JoinByOrganizationID)
		orgs.GET("/:id", g.Viewer(), orgHandler.GetOrganization)
		orgs.PUT("/:id", g.Admin(), orgHandler.UpdateOrganization)
		orgs.DELETE("/:id", g.Admin(), orgHandler.DeleteOrganization)
		orgs.POST("/:id/leave", g.Admin(), orgHandler.LeaveOrganization)
		orgs.POST("/:id/request-upgrade", g.Admin(), orgHandler.RequestRoleUpgrade)
		orgs.POST("/:id/invite-code", g.Admin(), orgHandler.GenerateInviteCode)
		orgs.GET("/:id/search-tenants", g.Admin(), orgHandler.SearchTenantsForInvite)
		orgs.GET("/:id/search-users", g.Admin(), orgHandler.SearchUsersForInvite)
		orgs.POST("/:id/invite", g.Admin(), orgHandler.InviteMember)
		orgs.GET("/:id/members", g.Viewer(), orgHandler.ListMembers)
		orgs.PUT("/:id/members/:tenant_id", g.Admin(), orgHandler.UpdateMemberRole)
		orgs.DELETE("/:id/members/:tenant_id", g.Admin(), orgHandler.RemoveMember)
		orgs.GET("/:id/join-requests", g.Admin(), orgHandler.ListJoinRequests)
		orgs.PUT("/:id/join-requests/:request_id/review", g.Admin(), orgHandler.ReviewJoinRequest)
		orgs.GET("/:id/shares", g.Viewer(), orgHandler.ListOrgShares)
		orgs.With(apiKeyRetrieve(apiKeyManageSpaces(apiKeyFullAccess()))).GET(
			"/:id/shared-knowledge-bases", g.Viewer(), orgHandler.ListOrganizationSharedKnowledgeBases,
		)
	}

	kbShares := g.apiKeyGroup(r.Group("/knowledge-bases/:id/shares"), apiKeyFullAccess())
	{
		kbShares.POST("", g.OwnedKBOrAdmin(), g.KBAccessRead("id"), orgHandler.ShareKnowledgeBase)
		kbShares.GET("", g.Viewer(), g.KBAccessRead("id"), orgHandler.ListKBShares)
		kbShares.PUT("/:share_id", g.OwnedKBOrAdmin(), g.KBAccessRead("id"), orgHandler.UpdateSharePermission)
		kbShares.DELETE("/:share_id", g.OwnedKBOrAdmin(), g.KBAccessRead("id"), orgHandler.RemoveShare)
	}

	g.apiKeyRoute(r, http.MethodGet, "/shared-knowledge-bases",
		apiKeyRetrieve(apiKeyManageSpaces(apiKeyFullAccess())), g.Viewer(), orgHandler.ListSharedKnowledgeBases)
}
