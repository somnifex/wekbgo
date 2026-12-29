package handler

// Concrete response bodies for Swagger. Handlers still write these
// shapes with gin.H; the structs exist so the documented JSON matches.

import (
	"time"

	"github.com/somnifex/wekbgo/internal/handler/dto"
	"github.com/somnifex/wekbgo/internal/models"
	"github.com/somnifex/wekbgo/internal/types"
)

// RefreshTokenResponse is the JSON body written by this handler.
type RefreshTokenResponse struct {
	Success      bool   `json:"success" example:"true"`
	Message      string `json:"message"`
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

// GetAuthConfigResponse is the JSON body written by this handler.
type GetAuthConfigResponse struct {
	Success                bool   `json:"success" example:"true"`
	RegistrationMode       string `json:"registration_mode"`
	AllowAllUsers          bool   `json:"allow_all_users"`
	AllowAllUsersEffective bool   `json:"allow_all_users_effective"`
	ComplexPasswordEnabled bool   `json:"complex_password_enabled"`
}

// ValidateTokenResponse is the JSON body written by this handler.
type ValidateTokenResponse struct {
	Success bool           `json:"success" example:"true"`
	Message string         `json:"message"`
	User    types.UserInfo `json:"user"`
}

// UpdateChunkResponse is the JSON body written by this handler.
type UpdateChunkResponse struct {
	Success       bool        `json:"success" example:"true"`
	Data          types.Chunk `json:"data"`
	SummaryStatus string      `json:"summary_status"`
	Description   string      `json:"description"`
}

// GetDeploymentCapabilitiesResponse is the JSON body written by this handler.
type GetDeploymentCapabilitiesResponse struct {
	Code int                        `json:"code"`
	Msg  string                     `json:"msg"`
	Data DeploymentCapabilitiesData `json:"data"`
}

// SuccessResponse is the JSON body written by this handler.
type SuccessResponse struct {
	Success bool `json:"success" example:"true" extensions:"x-agent"`
}

// UpdateKnowledgeResponse is the JSON body written by this handler.
type UpdateKnowledgeResponse struct {
	Message string          `json:"message"`
	Data    types.Knowledge `json:"data"`
	Success bool            `json:"success" example:"true"`
}

// KnowledgeSearchKnowledgeResponse is the JSON body written by this handler.
type KnowledgeSearchKnowledgeResponse struct {
	Total   int               `json:"total"`
	Success bool              `json:"success" example:"true"`
	Data    []types.Knowledge `json:"data"`
	HasMore bool              `json:"has_more"`
}

// FAQEntryPage is the page of entries the FAQ list writes.
type FAQEntryPage struct {
	Total    int64            `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
	Data     []types.FAQEntry `json:"data"`
}

// TagPageResult is the page of tags the tag list writes.
type TagPageResult struct {
	Total    int64                         `json:"total" extensions:"x-agent"`
	Page     int                           `json:"page" extensions:"x-agent"`
	PageSize int                           `json:"page_size" extensions:"x-agent"`
	Data     []types.KnowledgeTagWithStats `json:"data"`
}

// ListResponse is the JSON body written by this handler.
type ListResponse struct {
	Success                 bool                   `json:"success" example:"true"`
	Data                    []types.StorageBackend `json:"data"`
	DefaultStorageBackendID string                 `json:"default_storage_backend_id"`
}

// SuccessErrorResponse is the JSON body written by this handler.
type SuccessErrorResponse struct {
	Success bool   `json:"success" example:"true"`
	Error   string `json:"error,omitempty"`
}

// ListParserEnginesResponse is the JSON body written by this handler.
type ListParserEnginesResponse struct {
	DocreaderTransport string                   `json:"docreader_transport"`
	Connected          bool                     `json:"connected"`
	Code               int                      `json:"code"`
	Msg                string                   `json:"msg"`
	Data               []types.ParserEngineInfo `json:"data"`
	DocreaderAddr      string                   `json:"docreader_addr"`
}

// SetUserStatusResponse is the JSON body written by this handler.
type SetUserStatusResponse struct {
	User     types.UserInfo `json:"user"`
	IsActive bool           `json:"is_active"`
	Message  string         `json:"message"`
}

// ResetUserPasswordResponse is the JSON body written by this handler.
type ResetUserPasswordResponse struct {
	Message string `json:"message"`
}

// RetryArchivedRuntimeTasksResponse is the JSON body written by this handler.
type RetryArchivedRuntimeTasksResponse struct {
	Success  bool `json:"success" example:"true"`
	Requeued int  `json:"requeued"`
}

// PurgeArchivedRuntimeTasksResponse is the JSON body written by this handler.
type PurgeArchivedRuntimeTasksResponse struct {
	Success bool `json:"success" example:"true"`
	Deleted int  `json:"deleted"`
}

// TestStoreByIDResponse is the JSON body written by this handler.
type TestStoreByIDResponse struct {
	Error   string `json:"error,omitempty"`
	Version string `json:"version"`
	Success bool   `json:"success" example:"true"`
}

// TestStoreRawResponse is the JSON body written by this handler.
type TestStoreRawResponse struct {
	Success bool   `json:"success" example:"true"`
	Error   string `json:"error,omitempty"`
	Version string `json:"version"`
}

// AutoFixResponse is the JSON body written by this handler.
type AutoFixResponse struct {
	Fixed   int    `json:"fixed"`
	Message string `json:"message"`
}

// FolderMoveData is the data object of a knowledge-folder move or rename.
type FolderMoveData struct {
	MovedCount int    `json:"moved_count" extensions:"x-agent"`
	FolderPath string `json:"folder_path" extensions:"x-agent"`
}

// SubmittedTaskData is the data object of an async knowledge batch task.
// task_id is omitted when the knowledge base was already empty.
type SubmittedTaskData struct {
	TaskID       string `json:"task_id,omitempty"`
	DeletedCount int    `json:"deleted_count,omitempty" extensions:"x-agent"`
	ReparseCount int    `json:"reparse_count,omitempty" extensions:"x-agent"`
}

// SubmittedTaskResponse is success, message, and SubmittedTaskData.
type SubmittedTaskResponse struct {
	Success bool              `json:"success" example:"true"`
	Message string            `json:"message"`
	Data    SubmittedTaskData `json:"data"`
}

// TaskIDData is a task id payload.
type TaskIDData struct {
	TaskID string `json:"task_id" extensions:"x-agent"`
}

// PreferenceDefaults is the preference_defaults object on GET /auth/me.
type PreferenceDefaults struct {
	BrowserSearchInstructions string `json:"browser_search_instructions"`
}

type CurrentUserData struct {
	User               types.UserInfo     `json:"user"`
	PreferenceDefaults PreferenceDefaults `json:"preference_defaults"`
}

// Swag 将 dive 后的 required 误判为数组必填。此处只声明数组约束，元素由处理器校验。
type knowledgeSearchBody struct {
	Query            string   `json:"query" binding:"required" example:"北辰项目什么时候维护"`      // 查询文本，去掉首尾空白后不能为空。
	KnowledgeBaseIDs []string `json:"knowledge_base_ids" binding:"required,min=1,max=32"` // 同组知识库 ID，元素不能为空。
	KnowledgeIDs     []string `json:"knowledge_ids,omitempty" binding:"max=20"`           // 可选文档 ID，省略或空数组表示不限制文档。
} // @name internal_handler.KnowledgeSearchRequest

type imagePipelineValidationRequest struct {
	PipelineID types.ImagePipelineID `json:"pipeline_id"`
	Params     map[string]any        `json:"params"`
}

type imagePipelineValidationResult struct {
	Valid      bool `json:"valid"`
	Violations []struct {
		MessageKey string `json:"message_key"`
		Field      string `json:"field"`
	} `json:"violations"`
}

type modelDebugResult struct {
	OK           bool           `json:"ok"`
	ElapsedMS    int64          `json:"elapsed_ms"`
	Request      map[string]any `json:"request"`
	RawResponse  any            `json:"raw_response"`
	Observations map[string]any `json:"observations"`
	Error        string         `json:"error,omitempty"`
}

type refreshTokenBody struct {
	RefreshToken string `json:"refreshToken" binding:"required"`
}

type passwordChangeBody struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

type validateCredentialsBody struct {
	Type        string         `json:"type" binding:"required"`
	Credentials map[string]any `json:"credentials" binding:"required"`
}

type wikiIssueStatusBody struct {
	Status string `json:"status" binding:"required" enums:"pending,ignored,resolved"`
}

type docReaderAddressBody struct {
	Addr string `json:"addr" binding:"required"`
}

type modelResolveBody struct {
	Provider  string                   `json:"provider" binding:"required"`
	Model     string                   `json:"model"`
	BaseURL   string                   `json:"base_url"`
	ModelType string                   `json:"model_type"`
	Spec      *types.ModelSpecOverride `json:"spec"`
}

type mcpToolCatalogView struct {
	Groups       []types.MCPEndpointToolGroup      `json:"groups"`
	Tools        []types.MCPEndpointToolDefinition `json:"tools"`
	DefaultTools []string                          `json:"default_tools"`
}

type mcpEndpointView struct {
	ID                  string                              `json:"id"`
	Name                string                              `json:"name"`
	Description         string                              `json:"description"`
	Enabled             bool                                `json:"enabled"`
	HolderUserID        *string                             `json:"holder_user_id"`
	UserRoleIDs         []string                            `json:"user_role_ids"`
	ActionMode          types.CredentialActionMode          `json:"action_mode"`
	AllowedActions      []string                            `json:"allowed_actions"`
	AuthorizationStatus types.CredentialAuthorizationStatus `json:"authorization_status"`
	ExpiresAt           *time.Time                          `json:"expires_at"`
	TokenHint           string                              `json:"token_hint"`
	KnowledgeBaseIDs    []string                            `json:"knowledge_base_ids"`
	Tools               []string                            `json:"tools"`
	DefaultAgentID      string                              `json:"default_agent_id"`
	RateLimitPerMinute  int                                 `json:"rate_limit_per_minute"`
	Path                string                              `json:"path"`
	LastUsedAt          *time.Time                          `json:"last_used_at"`
	CreatedAt           time.Time                           `json:"created_at"`
	UpdatedAt           time.Time                           `json:"updated_at"`
	Token               string                              `json:"token,omitempty"` // 仅创建或轮换时返回明文令牌。
}

type identityMappingView struct {
	Users      map[string]string `json:"users"`
	Configured bool              `json:"configured"` // 是否已配置签名密钥。
}

type rebuildIndexResult struct {
	DocumentCount int      `json:"document_count"`
	TaskIDs       []string `json:"task_ids"` // 按批次返回，每批最多 200 个文档。
	Mode          string   `json:"mode" enums:"reparse,reembed"`
}

type modelResolveResult struct {
	Provider     string              `json:"provider"`
	API          string              `json:"api"`
	RemoteModel  string              `json:"remote_model"`
	Cataloged    bool                `json:"cataloged"`
	Model        models.ModelSpec    `json:"model"`
	Capabilities models.Capabilities `json:"capabilities"`
	BaseURL      string              `json:"base_url,omitempty"`
	URL          string              `json:"url,omitempty"`
}

type initializationResult struct {
	Models        []dto.ModelResponse `json:"models"`
	KnowledgeBase types.KnowledgeBase `json:"knowledge_base"`
}

type initializationConfigView struct {
	HasFiles           bool           `json:"hasFiles"`
	LLM                map[string]any `json:"llm,omitempty"`       // modelId、modelName、source、channelId
	Embedding          map[string]any `json:"embedding,omitempty"` // 模型信息及向量维度 dimension
	Multimodal         map[string]any `json:"multimodal"`          // enabled、vlm、modelId、descriptionLanguage、customInstructions、storageType
	DocumentSplitting  map[string]any `json:"documentSplitting"`   // chunkSize、chunkOverlap、separators、strategy、tokenLimit、languages、tableMetadataInstructions
	NodeExtract        map[string]any `json:"nodeExtract"`         // enabled、text、tags、nodes、relations、customInstructions
	QuestionGeneration map[string]any `json:"questionGeneration"`  // enabled、questionCount、modelId、customInstructions
}

type modelCheckResult struct {
	Available bool   `json:"available"` // 实际连通性。请求成功时也可能为 false。
	Message   string `json:"message"`
	Dimension int    `json:"dimension,omitempty"` // 仅向量模型测试返回。
}

type multimodalTestResult struct {
	Success        bool   `json:"success"`
	Caption        string `json:"caption,omitempty"`
	OCR            string `json:"ocr,omitempty"`
	Message        string `json:"message,omitempty"`
	ProcessingTime int64  `json:"processing_time"` // 毫秒
}
