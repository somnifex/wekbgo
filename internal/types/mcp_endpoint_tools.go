package types

import "strings"

type MCPEndpointToolGroup string

// Tool groups in display order.
const (
	MCPEndpointToolGroupRetrieve MCPEndpointToolGroup = "retrieve"
	MCPEndpointToolGroupChat     MCPEndpointToolGroup = "chat"
	MCPEndpointToolGroupWiki     MCPEndpointToolGroup = "wiki"
	MCPEndpointToolGroupIngest   MCPEndpointToolGroup = "ingest"
)

// MCP endpoint tool names. These are the names external MCP clients see.
// They intentionally differ from the agent-internal tool names where the
// external contract is simpler (one query, server-side session handling).
const (
	MCPEndpointToolListKnowledgeBases = "list_knowledge_bases"
	MCPEndpointToolUnified            = "retrieval_search"
	MCPEndpointToolGraphSearch        = "graph_search"
	MCPEndpointToolGraphPaths         = "graph_find_paths"
	MCPEndpointToolSearchKnowledge    = "search_knowledge"
	MCPEndpointToolGrepChunks         = "grep_chunks"
	MCPEndpointToolListDocuments      = "list_documents"
	MCPEndpointToolReadDocument       = "read_document"
	MCPEndpointToolAsk                = "ask"
	MCPEndpointToolWikiSearch         = "wiki_search"
	MCPEndpointToolWikiReadPage       = "wiki_read_page"
	MCPEndpointToolWikiIndex          = "wiki_index"
	MCPEndpointToolAddDocument        = "add_document"
	MCPEndpointToolUpdateDocument     = "update_document"
	MCPEndpointToolDeleteDocument     = "delete_document"
)

// MCPEndpointToolDefinition is the settings-facing description of one tool.
// Label and Description are i18n keys resolved by the frontend.
type MCPEndpointToolDefinition struct {
	Name        string               `json:"name"`
	Group       MCPEndpointToolGroup `json:"group"`
	Destructive bool                 `json:"destructive"`
}

// mcpEndpointToolCatalog is the ordered catalog. Order is the display order.
var mcpEndpointToolCatalog = []MCPEndpointToolDefinition{
	{Name: MCPEndpointToolListKnowledgeBases, Group: MCPEndpointToolGroupRetrieve},
	{Name: MCPEndpointToolSearchKnowledge, Group: MCPEndpointToolGroupRetrieve},
	{Name: MCPEndpointToolUnified, Group: MCPEndpointToolGroupRetrieve},
	{Name: MCPEndpointToolGraphSearch, Group: MCPEndpointToolGroupRetrieve},
	{Name: MCPEndpointToolGraphPaths, Group: MCPEndpointToolGroupRetrieve},
	{Name: MCPEndpointToolGrepChunks, Group: MCPEndpointToolGroupRetrieve},
	{Name: MCPEndpointToolListDocuments, Group: MCPEndpointToolGroupRetrieve},
	{Name: MCPEndpointToolReadDocument, Group: MCPEndpointToolGroupRetrieve},
	{Name: MCPEndpointToolAsk, Group: MCPEndpointToolGroupChat},
	{Name: MCPEndpointToolWikiSearch, Group: MCPEndpointToolGroupWiki},
	{Name: MCPEndpointToolWikiReadPage, Group: MCPEndpointToolGroupWiki},
	{Name: MCPEndpointToolWikiIndex, Group: MCPEndpointToolGroupWiki},
	{Name: MCPEndpointToolAddDocument, Group: MCPEndpointToolGroupIngest, Destructive: true},
	{Name: MCPEndpointToolUpdateDocument, Group: MCPEndpointToolGroupIngest, Destructive: true},
	{Name: MCPEndpointToolDeleteDocument, Group: MCPEndpointToolGroupIngest, Destructive: true},
}

// MCPEndpointToolCatalog returns a copy of the ordered tool catalog.
func MCPEndpointToolCatalog() []MCPEndpointToolDefinition {
	out := make([]MCPEndpointToolDefinition, len(mcpEndpointToolCatalog))
	copy(out, mcpEndpointToolCatalog)
	return out
}

// MCPEndpointToolGroups returns the groups in display order.
func MCPEndpointToolGroups() []MCPEndpointToolGroup {
	return []MCPEndpointToolGroup{
		MCPEndpointToolGroupRetrieve,
		MCPEndpointToolGroupChat,
		MCPEndpointToolGroupWiki,
		MCPEndpointToolGroupIngest,
	}
}

// DefaultMCPEndpointTools preserves the original read-only allowlist. New retrieval tools require opt-in.
func DefaultMCPEndpointTools() []string {
	out := make([]string, 0, len(mcpEndpointToolCatalog))
	for _, def := range mcpEndpointToolCatalog {
		if !def.Destructive && def.Name != MCPEndpointToolUnified && def.Name != MCPEndpointToolGraphSearch && def.Name != MCPEndpointToolGraphPaths {
			out = append(out, def.Name)
		}
	}
	return out
}

// LookupMCPEndpointTool returns the catalog entry for name.
func LookupMCPEndpointTool(name string) (MCPEndpointToolDefinition, bool) {
	name = strings.TrimSpace(name)
	for _, def := range mcpEndpointToolCatalog {
		if def.Name == name {
			return def, true
		}
	}
	return MCPEndpointToolDefinition{}, false
}

// NormalizeMCPEndpointTools drops unknown and duplicate names and returns
// the survivors in catalog order so the stored allowlist is canonical.
func NormalizeMCPEndpointTools(in []string) []string {
	wanted := map[string]struct{}{}
	for _, name := range in {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		wanted[name] = struct{}{}
	}
	out := make([]string, 0, len(wanted))
	for _, def := range mcpEndpointToolCatalog {
		if _, ok := wanted[def.Name]; ok {
			out = append(out, def.Name)
		}
	}
	return out
}

func MCPEndpointCapabilitiesForTools(tools []string) []string {
	groups := map[MCPEndpointToolGroup]bool{}
	for _, name := range tools {
		if def, ok := LookupMCPEndpointTool(name); ok {
			groups[def.Group] = true
		}
	}
	caps := []string{}
	if groups[MCPEndpointToolGroupRetrieve] || groups[MCPEndpointToolGroupWiki] || groups[MCPEndpointToolGroupChat] {
		caps = append(caps, string(APIKeyCapabilityRetrieve))
	}
	if groups[MCPEndpointToolGroupChat] {
		caps = append(caps, string(APIKeyCapabilityChat), string(APIKeyCapabilityReadAgents))
	}
	if groups[MCPEndpointToolGroupIngest] {
		caps = append(caps, string(APIKeyCapabilityIngest))
	}
	return caps
}

// MCPEndpointScope builds the API-key style scope that the MCP server
// attaches to every call on this endpoint, so downstream services apply the
// existing knowledge-base and capability checks unchanged.
func MCPEndpointScope(ep *MCPEndpoint) APIKeyScope {
	if ep == nil {
		return APIKeyScope{}
	}
	kbIDs := StringArray{}
	if len(ep.KnowledgeBaseIDs) > 0 {
		kbIDs = append(kbIDs, ep.KnowledgeBaseIDs...)
	}
	holderID := ""
	if ep.HolderUserID != nil {
		holderID = *ep.HolderUserID
	}
	return APIKeyScope{
		ScopeType:        APIKeyScopeApplication,
		HolderType:       HolderTypeUser,
		HolderID:         holderID,
		ActionMode:       ep.ActionMode,
		AllowedActions:   ep.AllowedActions,
		KnowledgeBaseIDs: kbIDs,
		Capabilities:     StringArray(MCPEndpointCapabilitiesForTools(ep.Tools)),
	}
}

func MCPEndpointAgentAllowed(agent *CustomAgent) bool {
	if agent == nil {
		return false
	}
	if agent.IsBuiltin || IsBuiltinAgentID(agent.ID) {
		for _, id := range GetBuiltinAgentIDs() {
			if id == agent.ID {
				return true
			}
		}
		return false
	}
	return false
}
