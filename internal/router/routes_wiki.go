package router

import (
	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/handler"
)

func RegisterWikiPageRoutes(r *gin.RouterGroup, wikiHandler *handler.WikiPageHandler, g *rbacGuards) {
	registerWikiResource(r.Group("/knowledge-bases/:id/wiki"), wikiHandler, g)
	registerWikiResource(r.Group("/knowledgebase/:id/wiki"), wikiHandler, g)
	wikiSearch := g.apiKeyGroup(r.Group("/wiki-search"), apiKeyRetrieve(apiKeyPolicy()))
	{
		wikiSearch.POST("", wikiHandler.SearchPagesAcross)
	}
}

func registerWikiResource(group *gin.RouterGroup, wikiHandler *handler.WikiPageHandler, g *rbacGuards) {
	wiki := g.apiKeyGroup(group, apiKeyIngest(apiKeyPolicy()))
	wikiRead := wiki.With(apiKeyRetrieve(apiKeyPolicy()))
	{
		// Page CRUD
		wikiRead.GET("/documents", g.KBAccessRead("id"), wikiHandler.ListDocuments)
		group.POST("/documents/retry", g.KBAccessWrite("id"), wikiHandler.RetryDocuments)
		wikiRead.GET("/pages", g.KBAccessRead("id"), wikiHandler.ListPages)
		wiki.POST("/pages", g.KBAccessWrite("id"), wikiHandler.CreatePage)
		wiki.PUT("/move-page", g.KBAccessWrite("id"), wikiHandler.MovePage)
		wikiRead.GET("/pages/*slug", g.KBAccessRead("id"), wikiHandler.GetPage)
		wiki.PUT("/pages/*slug", g.KBAccessWrite("id"), wikiHandler.UpdatePage)
		wiki.DELETE("/pages/*slug", g.KBAccessWrite("id"), wikiHandler.DeletePage)

		// Revision history (slug is a catch-all like /pages; revert carries
		// the slug in the body for the same reason move-page does)
		wikiRead.GET("/revisions/*slug", g.KBAccessRead("id"), wikiHandler.ListRevisions)
		wiki.POST("/revert", g.KBAccessWrite("id"), wikiHandler.RevertPage)

		// Folder tree (directory nodes)
		wikiRead.GET("/folders", g.KBAccessRead("id"), wikiHandler.ListFolders)
		wiki.POST("/folders", g.KBAccessWrite("id"), wikiHandler.CreateFolder)
		wiki.PUT("/folders/:folder_id", g.KBAccessWrite("id"), wikiHandler.UpdateFolder)
		wiki.DELETE("/folders/:folder_id", g.KBAccessWrite("id"), wikiHandler.DeleteFolder)

		// Special pages
		wikiRead.GET("/index", g.KBAccessRead("id"), wikiHandler.GetIndex)

		// Graph and stats
		wikiRead.GET("/graph", g.KBAccessRead("id"), wikiHandler.GetGraph)
		wikiRead.GET("/stats", g.KBAccessRead("id"), wikiHandler.GetStats)

		// Search and maintenance
		wikiRead.GET("/search", g.KBAccessRead("id"), wikiHandler.SearchPages)
		group.POST("/rebuild-links", g.KBAccessWrite("id"), wikiHandler.RebuildLinks)
		wikiRead.GET("/lint", g.KBAccessRead("id"), wikiHandler.Lint)
		group.POST("/auto-fix", g.KBAccessWrite("id"), wikiHandler.AutoFix)

		// Issues
		wikiRead.GET("/issues", g.KBAccessRead("id"), wikiHandler.ListIssues)
		wiki.PUT("/issues/:issue_id/status", g.KBAccessWrite("id"), wikiHandler.UpdateIssueStatus)
	}

}
