// Package policy 对服务端已核实的身份与资源执行独立授权判定。
package policy

// Action 是稳定的权限键，独立于 HTTP 路径和界面按钮。
type Action string

const (
	KBView             Action = "kb.view"
	KBDescribe         Action = "kb.describe"
	KBCreate           Action = "kb.create"
	KBRename           Action = "kb.rename"
	KBConfigure        Action = "kb.configure"
	KBDelete           Action = "kb.delete"
	KBCopy             Action = "kb.copy"
	KBPublish          Action = "kb.publish"
	KBKeyManage        Action = "kb.key.manage"
	KBOwnerTransfer    Action = "kb.owner.transfer"
	KBAuditView        Action = "kb.audit.view"
	KBDataSourceManage Action = "kb.datasource.manage"
	MemberView         Action = "member.view"
	MemberManage       Action = "member.manage"
	AssetView          Action = "asset.view"
	AssetPreview       Action = "asset.preview"
	AssetDownload      Action = "asset.download"
	AssetUpload        Action = "asset.upload"
	AssetMetadata      Action = "asset.metadata"
	AssetEnable        Action = "asset.enable"
	AssetConvert       Action = "asset.convert"
	AssetExport        Action = "asset.export"
	AssetMove          Action = "asset.move"
	GraphEntityManage  Action = "graph.entity.manage"
	EvaluationView     Action = "evaluation.view"
	EvaluationDataset  Action = "evaluation.dataset.manage"
	EvaluationManage   Action = "evaluation.manage"
	EvaluationExport   Action = "evaluation.export"
	EvaluationRun      Action = "evaluation.run"
	SearchDiagnostics  Action = "search.diagnostics.view"
	SearchExecute      Action = "search.execute"
	SearchCitationView Action = "search.citation.view"
	SearchAnswerUse    Action = "search.answer.use"
	ContentView        Action = "content.view"
	ContentEdit        Action = "content.edit"
	ContentDelete      Action = "content.delete"
	ContentTagManage   Action = "content.tag.manage"
	IndexRebuild       Action = "index.rebuild"
	TaskView           Action = "task.view"
	TaskCancel         Action = "task.cancel"
	TaskRetry          Action = "task.retry"
	PlatformAuditView  Action = "platform.audit.view"

	// IAM atomic actions (Platform resource kind)
	IAMUserRead             Action = "iam.user.read"
	IAMUserCreate           Action = "iam.user.create"
	IAMUserUpdate           Action = "iam.user.update"
	IAMUserDisable          Action = "iam.user.disable"
	IAMUserEnable           Action = "iam.user.enable"
	IAMRoleRead             Action = "iam.role.read"
	IAMRoleCreate           Action = "iam.role.create"
	IAMRoleUpdate           Action = "iam.role.update"
	IAMRoleDelete           Action = "iam.role.delete"
	IAMRoleDisable          Action = "iam.role.disable"
	IAMRoleEnable           Action = "iam.role.enable"
	IAMRolePermissionRead   Action = "iam.role.permission.read"
	IAMRolePermissionManage Action = "iam.role.permission.manage"
	IAMRoleAssignmentRead   Action = "iam.role.assignment.read"
	IAMRoleAssignmentGrant  Action = "iam.role.assignment.grant"
	IAMRoleAssignmentRevoke Action = "iam.role.assignment.revoke"
	IAMKBRead               Action = "iam.kb.read"
	IAMKBGrantRead          Action = "iam.kb.grant.read"
	IAMKBGrantRole          Action = "iam.kb.grant.role"
	IAMKBGrantUser          Action = "iam.kb.grant.user"
	IAMKBGrantRevoke        Action = "iam.kb.grant.revoke"
	IAMPermissionRead       Action = "iam.permission.read"
	IAMAuditRead            Action = "iam.audit.read"
)

// Preset 只表示内置模板。自定义角色由授权来源按每条绑定分别展开为 Actions。
type Preset string

const (
	Viewer   Preset = "viewer"
	Editor   Preset = "editor"
	Owner    Preset = "owner"
	Retrieve Preset = "retrieve"
	Read     Preset = "read"
	Maintain Preset = "maintain"
)

// 空模板表示该类主体的内置模板均不包含该动作。
type actionRule struct {
	resource      ResourceKind
	user, machine Preset
}

var actions = map[Action]actionRule{
	KBView:             {KnowledgeBase, Viewer, Retrieve},
	KBDescribe:         {KnowledgeBase, Owner, ""},
	KBCreate:           {KnowledgeBase, Owner, ""},
	KBRename:           {KnowledgeBase, Owner, ""},
	KBConfigure:        {KnowledgeBase, Owner, ""},
	KBDelete:           {KnowledgeBase, Owner, ""},
	KBCopy:             {KnowledgeBase, Owner, ""},
	KBPublish:          {KnowledgeBase, Owner, ""},
	KBKeyManage:        {KnowledgeBase, Owner, ""},
	KBOwnerTransfer:    {KnowledgeBase, Owner, ""},
	KBAuditView:        {KnowledgeBase, Owner, ""},
	KBDataSourceManage: {KnowledgeBase, Owner, ""},
	MemberView:         {KnowledgeBase, Owner, ""},
	MemberManage:       {KnowledgeBase, Owner, ""},
	AssetView:          {KnowledgeBase, Viewer, Read},
	AssetPreview:       {KnowledgeBase, Owner, Read},
	AssetDownload:      {KnowledgeBase, Owner, Read},
	AssetUpload:        {KnowledgeBase, Editor, Maintain},
	AssetMetadata:      {KnowledgeBase, Editor, Maintain},
	AssetEnable:        {KnowledgeBase, Owner, Maintain},
	AssetConvert:       {KnowledgeBase, Editor, Maintain},
	AssetExport:        {KnowledgeBase, Owner, Read},
	AssetMove:          {KnowledgeBase, Owner, Maintain},
	GraphEntityManage:  {KnowledgeBase, Owner, ""},
	EvaluationView:     {KnowledgeBase, Owner, ""},
	EvaluationDataset:  {KnowledgeBase, Owner, ""},
	EvaluationManage:   {KnowledgeBase, Owner, ""},
	EvaluationExport:   {KnowledgeBase, Owner, ""},
	EvaluationRun:      {KnowledgeBase, Owner, ""},
	SearchDiagnostics:  {KnowledgeBase, Owner, ""},
	SearchExecute:      {KnowledgeBase, Viewer, Retrieve},
	SearchCitationView: {KnowledgeBase, Owner, Read},
	SearchAnswerUse:    {KnowledgeBase, Viewer, ""},
	ContentView:        {KnowledgeBase, Viewer, Read},
	ContentEdit:        {KnowledgeBase, Editor, ""},
	ContentDelete:      {KnowledgeBase, Owner, ""},
	ContentTagManage:   {KnowledgeBase, Editor, Maintain},
	IndexRebuild:       {KnowledgeBase, Owner, ""},
	TaskView:           {KnowledgeBase, Editor, ""},
	TaskCancel:         {KnowledgeBase, Owner, ""},
	TaskRetry:          {KnowledgeBase, Owner, ""},
	PlatformAuditView:  {Platform, "", ""},

	IAMUserRead:             {Platform, "", ""},
	IAMUserCreate:           {Platform, "", ""},
	IAMUserUpdate:           {Platform, "", ""},
	IAMUserDisable:          {Platform, "", ""},
	IAMUserEnable:           {Platform, "", ""},
	IAMRoleRead:             {Platform, "", ""},
	IAMRoleCreate:           {Platform, "", ""},
	IAMRoleUpdate:           {Platform, "", ""},
	IAMRoleDelete:           {Platform, "", ""},
	IAMRoleDisable:          {Platform, "", ""},
	IAMRoleEnable:           {Platform, "", ""},
	IAMRolePermissionRead:   {Platform, "", ""},
	IAMRolePermissionManage: {Platform, "", ""},
	IAMRoleAssignmentRead:   {Platform, "", ""},
	IAMRoleAssignmentGrant:  {Platform, "", ""},
	IAMRoleAssignmentRevoke: {Platform, "", ""},
	IAMKBRead:               {Platform, "", ""},
	IAMKBGrantRead:          {Platform, "", ""},
	IAMKBGrantRole:          {Platform, "", ""},
	IAMKBGrantUser:          {Platform, "", ""},
	IAMKBGrantRevoke:        {Platform, "", ""},
	IAMPermissionRead:       {Platform, "", ""},
	IAMAuditRead:            {Platform, "", ""},
}

// Assignable 允许自定义角色补充业务动作。所有权、凭据和成员委派单独管理。
func (a Action) Assignable() bool {
	if def, ok := LookupAction(a); ok {
		return def.Assignable
	}
	return false
}

func (p Preset) includes(minimum Preset) bool {
	switch p {
	case Viewer, Retrieve:
		return p == minimum
	case Editor:
		return minimum == Viewer || minimum == Editor
	case Owner:
		return minimum == Owner || Editor.includes(minimum)
	case Read:
		return minimum == Retrieve || minimum == Read
	case Maintain:
		return minimum == Maintain || Read.includes(minimum)
	default:
		return false
	}
}
