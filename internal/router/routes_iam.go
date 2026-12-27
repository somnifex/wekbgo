package router

import (
	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/handler"
)

// RegisterIAMRoutes registers unified role, delegation, knowledge-base grant,
// personal credential preview, and system-admin service account routes.
func RegisterIAMRoutes(
	r *gin.RouterGroup,
	iamHandler *handler.IAMHandler,
	saHandler *handler.ServiceAccountHandler,
	g *rbacGuards,
) {
	if iamHandler != nil {
		iam := g.apiKeyGroup(r.Group("/iam"), apiKeyManageIAM(apiKeyPolicy()))
		{
			iam.GET("/permissions", iamHandler.PermissionCatalog)
			iam.GET("/me/summary", iamHandler.MyIAMSummary)

			iam.GET("/roles", iamHandler.ListRoles)
			iam.POST("/roles", iamHandler.CreateRole)
			iam.GET("/roles/:role_id", iamHandler.GetRole)
			iam.PUT("/roles/:role_id", iamHandler.UpdateRole)
			iam.PATCH("/roles/:role_id/status", iamHandler.SetRoleStatus)
			iam.DELETE("/roles/:role_id", iamHandler.DeleteRole)
			iam.PUT("/roles/:role_id/permissions", iamHandler.SetRolePermissions)
			iam.PUT("/roles/:role_id/scopes", iamHandler.SetRoleScopes)
			iam.GET("/roles/:role_id/impact", iamHandler.PreviewRoleImpact)

			iam.GET("/users/:user_id/roles", iamHandler.ListUserRoles)
			iam.POST("/users/:user_id/roles", iamHandler.GrantUserRole)
			iam.DELETE("/users/:user_id/roles/:user_role_id", iamHandler.RevokeUserRole)

			iam.GET("/knowledge-bases/:id/grants", iamHandler.ListKBGrants)
			iam.POST("/knowledge-bases/:id/owners", iamHandler.AddKBOwner)
			iam.DELETE("/knowledge-bases/:id/owners/:user_id", iamHandler.RemoveKBOwner)
			iam.PUT("/knowledge-bases/:id/role-grants", iamHandler.UpsertKBRoleGrant)
			iam.DELETE("/knowledge-bases/:id/role-grants/:role_id", iamHandler.RevokeKBRoleGrant)
			iam.PUT("/knowledge-bases/:id/user-grants", iamHandler.UpsertKBUserGrant)
			iam.DELETE("/knowledge-bases/:id/user-grants/:user_id", iamHandler.RevokeKBUserGrant)

			iam.GET("/audit-log", iamHandler.ListIAMAuditLog)
		}

		// Web sessions can inspect their own roles, knowledge base access and credential scope.
		me := r.Group("/me")
		{
			me.GET("/roles", iamHandler.ListMyRoles)
			me.GET("/access-summary", iamHandler.MyAccessSummary)
			me.GET("/knowledge-base-permissions", iamHandler.ListMyKBPermissions)
			me.POST("/credential-scope/preview", iamHandler.PreviewMyCredentialScope)
		}
	}

	if saHandler != nil {
		sa := r.Group("/system/admin/service-accounts", g.SystemAdmin())
		{
			sa.GET("", saHandler.List)
			sa.POST("", saHandler.Create)
			sa.GET("/:id", saHandler.Get)
			sa.PUT("/:id", saHandler.Update)
			sa.DELETE("/:id", saHandler.Delete)
			sa.POST("/:id/roles", saHandler.GrantRole)
			sa.DELETE("/:id/roles/:sa_role_id", saHandler.RevokeRole)
			sa.GET("/:id/api-keys", saHandler.ListKeys)
			sa.POST("/:id/credential-scope/preview", saHandler.PreviewKeyScope)
			sa.POST("/:id/api-keys", saHandler.IssueKey)
			sa.DELETE("/:id/api-keys/:key_id", saHandler.RevokeKey)
		}
	}
}
