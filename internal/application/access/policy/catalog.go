package policy

import "strings"

// ActionDefinition describes metadata for one atomic permission.
type ActionDefinition struct {
	Action        Action       `json:"action"`
	Resource      ResourceKind `json:"resource"`
	Category      string       `json:"category"`
	Assignable    bool         `json:"assignable"`
	Delegable     bool         `json:"delegable"`
	APIKeyAllowed bool         `json:"api_key_allowed"`
	MCPAllowed    bool         `json:"mcp_allowed"`
	ReadOnly      bool         `json:"read_only"`
}

var forbiddenActions = map[string]struct{}{
	"system.admin.grant":      {},
	"system.admin.revoke":     {},
	"system.root":             {},
	"system.bootstrap.manage": {},
	"platform.key.manage":     {},
	"service_account.manage":  {},
}

// IsForbiddenSystemAction reports whether an action code is permanently reserved.
func IsForbiddenSystemAction(action string) bool {
	_, ok := forbiddenActions[strings.ToLower(strings.TrimSpace(action))]
	return ok
}

var actionCatalog = []ActionDefinition{
	// KnowledgeBase
	{Action: KBView, Resource: KnowledgeBase, Category: "kb", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: true},
	{Action: KBDescribe, Resource: KnowledgeBase, Category: "kb", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: true},
	{Action: KBCreate, Resource: KnowledgeBase, Category: "kb", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: KBRename, Resource: KnowledgeBase, Category: "kb", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: KBConfigure, Resource: KnowledgeBase, Category: "kb", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: KBDelete, Resource: KnowledgeBase, Category: "kb", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: KBCopy, Resource: KnowledgeBase, Category: "kb", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: KBPublish, Resource: KnowledgeBase, Category: "kb", Assignable: true, Delegable: true, APIKeyAllowed: false, MCPAllowed: false, ReadOnly: false},
	{Action: KBKeyManage, Resource: KnowledgeBase, Category: "kb_admin", Assignable: true, Delegable: true, APIKeyAllowed: false, MCPAllowed: false, ReadOnly: false},
	{Action: KBOwnerTransfer, Resource: KnowledgeBase, Category: "kb_admin", Assignable: false, Delegable: false, APIKeyAllowed: false, MCPAllowed: false, ReadOnly: false},
	{Action: KBAuditView, Resource: KnowledgeBase, Category: "kb_admin", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: true},
	{Action: KBDataSourceManage, Resource: KnowledgeBase, Category: "kb_admin", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: MemberView, Resource: KnowledgeBase, Category: "member", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: true},
	{Action: MemberManage, Resource: KnowledgeBase, Category: "member", Assignable: true, Delegable: true, APIKeyAllowed: false, MCPAllowed: false, ReadOnly: false},

	// Asset
	{Action: AssetView, Resource: KnowledgeBase, Category: "asset", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: true},
	{Action: AssetPreview, Resource: KnowledgeBase, Category: "asset", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: true},
	{Action: AssetDownload, Resource: KnowledgeBase, Category: "asset", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: true},
	{Action: AssetUpload, Resource: KnowledgeBase, Category: "asset", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: false},
	{Action: AssetMetadata, Resource: KnowledgeBase, Category: "asset", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: false},
	{Action: AssetEnable, Resource: KnowledgeBase, Category: "asset", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: AssetConvert, Resource: KnowledgeBase, Category: "asset", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: AssetExport, Resource: KnowledgeBase, Category: "asset", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: true},
	{Action: AssetMove, Resource: KnowledgeBase, Category: "asset", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},

	// Search
	{Action: GraphEntityManage, Resource: KnowledgeBase, Category: "graph", Assignable: true, Delegable: true, APIKeyAllowed: false, ReadOnly: false},
	{Action: EvaluationView, Resource: KnowledgeBase, Category: "evaluation", Assignable: true, Delegable: true, APIKeyAllowed: true, ReadOnly: true},
	{Action: EvaluationDataset, Resource: KnowledgeBase, Category: "evaluation", Assignable: true, Delegable: true, APIKeyAllowed: true, ReadOnly: false},
	{Action: EvaluationManage, Resource: KnowledgeBase, Category: "evaluation", Assignable: true, Delegable: true, APIKeyAllowed: true, ReadOnly: false},
	{Action: EvaluationExport, Resource: KnowledgeBase, Category: "evaluation", Assignable: true, Delegable: true, APIKeyAllowed: true, ReadOnly: false},
	{Action: EvaluationRun, Resource: KnowledgeBase, Category: "evaluation", Assignable: true, Delegable: true, APIKeyAllowed: true},
	{Action: SearchDiagnostics, Resource: KnowledgeBase, Category: "diagnostics", Assignable: true, Delegable: true, APIKeyAllowed: true, ReadOnly: true},
	{Action: SearchExecute, Resource: KnowledgeBase, Category: "search", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: true},
	{Action: SearchCitationView, Resource: KnowledgeBase, Category: "search", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: true},
	{Action: SearchAnswerUse, Resource: KnowledgeBase, Category: "search", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: true},

	// Content
	{Action: ContentView, Resource: KnowledgeBase, Category: "content", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: true},
	{Action: ContentEdit, Resource: KnowledgeBase, Category: "content", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: false},
	{Action: ContentDelete, Resource: KnowledgeBase, Category: "content", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: true, ReadOnly: false},
	{Action: ContentTagManage, Resource: KnowledgeBase, Category: "content", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},

	// Task & Index
	{Action: IndexRebuild, Resource: KnowledgeBase, Category: "task", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: TaskView, Resource: KnowledgeBase, Category: "task", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: true},
	{Action: TaskCancel, Resource: KnowledgeBase, Category: "task", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: TaskRetry, Resource: KnowledgeBase, Category: "task", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},

	// IAM
	{Action: IAMUserRead, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: true},
	{Action: IAMUserCreate, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMUserUpdate, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMUserDisable, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMUserEnable, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMRoleRead, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: true},
	{Action: IAMRoleCreate, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMRoleUpdate, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMRoleDelete, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMRoleDisable, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMRoleEnable, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMRolePermissionRead, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: true},
	{Action: IAMRolePermissionManage, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMRoleAssignmentRead, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: true},
	{Action: IAMRoleAssignmentGrant, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMRoleAssignmentRevoke, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMKBRead, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: true},
	{Action: IAMKBGrantRead, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: true},
	{Action: IAMKBGrantRole, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMKBGrantUser, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMKBGrantRevoke, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: false},
	{Action: IAMPermissionRead, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: true},
	{Action: IAMAuditRead, Resource: Platform, Category: "iam", Assignable: true, Delegable: true, APIKeyAllowed: true, MCPAllowed: false, ReadOnly: true},
}

var actionCatalogMap = func() map[Action]ActionDefinition {
	m := make(map[Action]ActionDefinition, len(actionCatalog))
	for _, def := range actionCatalog {
		m[def.Action] = def
	}
	return m
}()

// ActionCatalog returns a copy of the ordered atomic permission catalog.
func ActionCatalog() []ActionDefinition {
	out := make([]ActionDefinition, len(actionCatalog))
	copy(out, actionCatalog)
	return out
}

// LookupAction returns the definition for an atomic action.
func LookupAction(a Action) (ActionDefinition, bool) {
	def, ok := actionCatalogMap[a]
	return def, ok
}

// AllKBActions returns every knowledge-base-scoped action.
func AllKBActions() []Action {
	out := make([]Action, 0, len(actionCatalog))
	for _, def := range actionCatalog {
		if def.Resource == KnowledgeBase {
			out = append(out, def.Action)
		}
	}
	return out
}

// IsIAMAction reports whether an action belongs to the IAM category.
func IsIAMAction(a Action) bool {
	def, ok := actionCatalogMap[a]
	return ok && def.Category == "iam"
}

// IsKBAction reports whether an action targets a knowledge base.
func IsKBAction(a Action) bool {
	def, ok := actionCatalogMap[a]
	return ok && def.Resource == KnowledgeBase
}
