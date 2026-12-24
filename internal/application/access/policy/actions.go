// Package policy 对服务端已核实的身份与资源执行独立授权判定。
package policy

// Action 是稳定的权限键，独立于 HTTP 路径和界面按钮。
type Action string

const (
	SpaceView            Action = "space.view"
	SpaceDescribe        Action = "space.describe"
	SpaceRename          Action = "space.rename"
	SpacePublish         Action = "space.publish"
	SpaceKeyManage       Action = "space.key.manage"
	MemberView           Action = "member.view"
	MemberManage         Action = "member.manage"
	AssetView            Action = "asset.view"
	AssetPreview         Action = "asset.preview"
	AssetDownload        Action = "asset.download"
	AssetUpload          Action = "asset.upload"
	AssetMetadata        Action = "asset.metadata"
	AssetEnable          Action = "asset.enable"
	AssetConvert         Action = "asset.convert"
	SearchExecute        Action = "search.execute"
	SearchCitationView   Action = "search.citation.view"
	SearchAnswerUse      Action = "search.answer.use"
	ContentEdit          Action = "content.edit"
	ContentDelete        Action = "content.delete"
	IndexRebuild         Action = "index.rebuild"
	TaskView             Action = "task.view"
	TaskCancel           Action = "task.cancel"
	PlatformAuditView    Action = "platform.audit.view"
	PlatformTenantManage Action = "platform.tenant.manage"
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
	SpaceView:            {KnowledgeBase, Viewer, Retrieve},
	SpaceDescribe:        {KnowledgeBase, Owner, ""},
	SpaceRename:          {KnowledgeBase, Owner, ""},
	SpacePublish:         {KnowledgeBase, Owner, ""},
	SpaceKeyManage:       {KnowledgeBase, Owner, ""},
	MemberView:           {KnowledgeBase, Owner, ""},
	MemberManage:         {KnowledgeBase, Owner, ""},
	AssetView:            {KnowledgeBase, Viewer, Read},
	AssetPreview:         {KnowledgeBase, Owner, Read},
	AssetDownload:        {KnowledgeBase, Owner, Read},
	AssetUpload:          {KnowledgeBase, Editor, Maintain},
	AssetMetadata:        {KnowledgeBase, Editor, Maintain},
	AssetEnable:          {KnowledgeBase, Owner, Maintain},
	AssetConvert:         {KnowledgeBase, Editor, Maintain},
	SearchExecute:        {KnowledgeBase, Viewer, Retrieve},
	SearchCitationView:   {KnowledgeBase, Owner, Read},
	SearchAnswerUse:      {KnowledgeBase, Viewer, ""},
	ContentEdit:          {KnowledgeBase, Editor, ""},
	ContentDelete:        {KnowledgeBase, Owner, ""},
	IndexRebuild:         {KnowledgeBase, Owner, ""},
	TaskView:             {KnowledgeBase, Editor, ""},
	TaskCancel:           {KnowledgeBase, Owner, ""},
	PlatformAuditView:    {Platform, "", ""},
	PlatformTenantManage: {Platform, "", ""},
}

// Assignable 允许自定义角色补充业务动作。所有权、凭据和成员委派单独管理。
func (a Action) Assignable() bool {
	switch a {
	case AssetPreview, AssetDownload, AssetUpload, AssetMetadata, AssetConvert, SearchCitationView, ContentEdit, ContentDelete, IndexRebuild, TaskView, TaskCancel:
		return true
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
