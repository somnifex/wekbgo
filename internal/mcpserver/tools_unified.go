package mcpserver

import (
	"context"
	"encoding/json"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/somnifex/wekbgo/internal/types"
)

func unifiedTool(name string) mcp.Tool {
	return mcp.NewTool(name, mcp.WithDescription("Search live knowledge evidence. Graph tools return ordered relationships and verified chunk IDs. No cross-KB paths."),
		mcp.WithString("query", mcp.Required()), mcp.WithArray("knowledge_base_ids", mcp.WithStringItems()), mcp.WithArray("knowledge_ids", mcp.WithStringItems()),
		mcp.WithString("mode", mcp.Enum("auto", "hybrid", "wiki", "graph", "combined")), mcp.WithNumber("top_k"), mcp.WithNumber("max_hops"), mcp.WithString("direction", mcp.Enum("in", "out", "both")), mcp.WithString("target"), readOnlyEndpointAnnotations())
}
func (s *Server) handleUnified(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	ep, err := endpointFromContext(ctx)
	if err != nil || !ep.HasTool(req.Params.Name) {
		return mcp.NewToolResultError("unauthorized"), nil
	}
	selectors, err := optionalKnowledgeBaseSelectors(req)
	if err != nil {
		return mcp.NewToolResultError("invalid scope"), nil
	}
	bases, err := s.selectKnowledgeBases(ctx, ep, selectors)
	if err != nil {
		return mcp.NewToolResultError("knowledge base unavailable"), nil
	}
	q := types.UnifiedQuery{Query: req.GetString("query", ""), Mode: req.GetString("mode", "auto"), TopK: req.GetInt("top_k", 10), Graph: types.PathOptions{MaxHops: req.GetInt("max_hops", 2), Direction: req.GetString("direction", "both"), Target: req.GetString("target", "")}}
	if _, supplied := req.GetArguments()["knowledge_ids"]; supplied {
		q.Documents, err = req.RequireStringSlice("knowledge_ids")
		if err != nil || len(q.Documents) == 0 {
			return mcp.NewToolResultError("invalid document scope"), nil
		}
	}
	for _, kb := range bases {
		q.KBs = append(q.KBs, kb.ID)
	}
	switch req.Params.Name {
	case types.MCPEndpointToolGraphSearch:
		q.Mode = "graph"
		q.Graph.MaxHops = 1
	case types.MCPEndpointToolGraphPaths:
		q.Mode = "graph"
	}
	out, err := s.kbService.UnifiedSearch(ctx, q)
	if err != nil {
		return mcp.NewToolResultError("retrieval failed or scope denied"), nil
	}
	data, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	return mcp.NewToolResultText(string(data)), nil
}
