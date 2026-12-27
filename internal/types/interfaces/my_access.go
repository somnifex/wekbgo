package interfaces

import (
	"time"

	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/types"
)

// MyRole 仅包含本人可见字段，不暴露授权人、分配记录 ID 或管理范围。
type MyRole struct {
	RoleID   string         `json:"role_id"`
	RoleName string         `json:"role_name"`
	RoleCode string         `json:"role_code"`
	RoleKind types.RoleKind `json:"role_kind"`
	// 角色分配状态，依次为生效中、未生效、已过期、已停用。
	Status string `json:"status" enums:"active,pending,expired,disabled"`
	// 分配生效时间。为空时自分配时生效。
	StartsAt *time.Time `json:"starts_at" format:"date-time" extensions:"x-nullable"`
	// 分配到期时间。为空时无固定期限。
	ExpiresAt *time.Time `json:"expires_at" format:"date-time" extensions:"x-nullable"`
	// 该角色贡献至少一项有效权限的可见知识库数。不同角色的计数可能重叠。
	KnowledgeBaseCount int `json:"knowledge_base_count"`
}

type MyAccessSummary struct {
	// 本次查询用于判断授权有效期的时间。
	EvaluatedAt time.Time `json:"evaluated_at" format:"date-time"`
	// 当前账号的系统管理员身份，独立于角色分配。
	IsSystemAdmin bool `json:"is_system_admin"`
	// 本人的角色分配，包含未生效、已过期和已停用的记录。
	Roles []MyRole `json:"roles"`
	// 筛选前的可见知识库统计。total 为去重总数，read、write、manage、full、custom 分别统计各等级。
	Stats map[string]int `json:"knowledge_base_stats"`
}

type MyKBFilter struct {
	Page     int    `form:"page,default=1" binding:"min=1"`
	PageSize int    `form:"page_size,default=20" binding:"min=1,max=100"`
	Keyword  string `form:"keyword"`
	Level    string `form:"level" binding:"omitempty,oneof=read write manage full custom"`
	Source   string `form:"source" binding:"omitempty,oneof=role direct owner all_users system_admin assigned"`
	RoleID   string `form:"role_id"`
}

type MyKBPage struct {
	MyAccessSummary
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
	// 筛选后、分页前的知识库总数。
	Total int `json:"total"`
	// 全部知识库操作，用于对照已获和未获权限。
	AllActions []policy.Action `json:"all_actions"`
	// 当前页的知识库权限明细。无匹配时返回空数组。
	Items []MyKBAccess `json:"items"`
}

type MyKBSource struct {
	// 依次为角色授权、用户直接授权、所有者、全员可见、系统管理员。
	Type string `json:"type" enums:"role,direct,owner,all_users,system_admin"`
	// 仅角色授权返回此字段，对应本次响应中 roles 的 role_id。
	RoleID string `json:"role_id,omitempty"`
	// 该来源授予的有效操作，同一操作可以由多个来源授予。
	Actions []policy.Action `json:"actions"`
	// 来源到期时间。角色授权取角色分配与库内授权中较早的到期时间。为空时无固定期限。
	ExpiresAt *time.Time `json:"expires_at" format:"date-time" extensions:"x-nullable"`
}

type MyKBAccess struct {
	KBID    string `json:"kb_id"`
	Name    string `json:"kb_name"`
	IsOwner bool   `json:"is_owner"`
	// 展示等级，依次为只读、读写、管理、所有、自定义。所有包含转让知识库的权限。
	Level string `json:"level" enums:"read,write,manage,full,custom"`
	// 只读、读写或管理等级缺少对应角色模板中的部分操作时为 true。
	Limited bool `json:"limited"`
	// 当前用户在本库获准的全部操作。跨库操作还需校验其他涉及的知识库。
	AllowedActions []policy.Action `json:"allowed_actions"`
	// 所有实际授予权限的来源，保留重叠授权。
	Sources []MyKBSource `json:"sources"`
}
