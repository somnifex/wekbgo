package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/service"
	"github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/handler/dto"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"net/http"
	"slices"
)

type ModelChannelHandler struct {
	svc    *service.ModelChannelService
	models interfaces.ModelService
}

func NewModelChannelHandler(s *service.ModelChannelService, m interfaces.ModelService) *ModelChannelHandler {
	return &ModelChannelHandler{s, m}
}

type channelRequest struct {
	Name          string            `json:"name"`
	Provider      string            `json:"provider"`
	Source        types.ModelSource `json:"source"`
	BaseURL       *string           `json:"base_url"`
	InterfaceType string            `json:"interface_type"`
	ExtraConfig   map[string]string `json:"extra_config"`
	Status        string            `json:"status"`
	APIKey        *string           `json:"api_key"`
	AppSecret     *string           `json:"app_secret"`
	CustomHeaders map[string]string `json:"custom_headers"`
}
type batchRequest struct {
	Models []ModelInput `json:"models"`
}
type batchResult struct {
	Index int                `json:"index"`
	Model *dto.ModelResponse `json:"model,omitempty"`
	Error string             `json:"error,omitempty"`
}
type channelModelsResponse struct {
	Channel *channelResponse     `json:"channel"`
	Models  []*dto.ModelResponse `json:"models"`
}

func (r channelRequest) apply(c *types.ModelChannel) error {
	if (r.Provider != "" && r.Provider != c.Provider) || (r.Source != "" && r.Source != c.Source) {
		c.Secrets = types.ChannelSecrets{}
		c.ExtraConfig = nil
		c.BaseURL, c.InterfaceType = "", ""
	}
	if r.APIKey != nil {
		c.Secrets.APIKey = *r.APIKey
	}
	if r.AppSecret != nil {
		c.Secrets.AppSecret = *r.AppSecret
	}
	if r.Name != "" {
		c.Name = r.Name
	}
	if r.Status != "" {
		c.Status = r.Status
	}
	if r.Source != "" {
		c.Source = r.Source
	}
	if c.Source == "" {
		c.Source = types.ModelSourceRemote
	}
	if r.Provider != "" {
		c.Provider = r.Provider
	}
	if r.BaseURL != nil {
		c.BaseURL = *r.BaseURL
	}
	if r.InterfaceType != "" {
		c.InterfaceType = r.InterfaceType
	}
	if r.ExtraConfig != nil {
		c.ExtraConfig = r.ExtraConfig
	}
	if r.CustomHeaders != nil {
		c.Secrets.CustomHeaders = r.CustomHeaders
	}
	return nil
}
func channelError(c *gin.Context, err error) {
	if e, ok := errors.IsAppError(err); ok {
		_ = c.Error(e)
		return
	}
	_ = c.Error(errors.NewInternalServerError("model channel operation failed"))
}
func channelData(c *gin.Context, data any, err error) {
	if err != nil {
		channelError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}

type channelResponse struct {
	types.ModelChannel
	Credentials map[string]dto.CredentialFieldMetadata `json:"credentials,omitempty"`
	HeaderNames []string                               `json:"header_names,omitempty"`
}

func channelView(c *gin.Context, ch *types.ModelChannel) *channelResponse {
	if ch == nil {
		return nil
	}
	v := &channelResponse{ModelChannel: *ch}
	v.Secrets = types.ChannelSecrets{}
	if dto.CanViewIntegrationSecrets(c.Request.Context()) {
		v.Credentials = map[string]dto.CredentialFieldMetadata{"api_key": {Configured: ch.Secrets.APIKey != ""}, "app_secret": {Configured: ch.Secrets.AppSecret != ""}}
		for k := range ch.Secrets.CustomHeaders {
			v.HeaderNames = append(v.HeaderNames, k)
		}
		slices.Sort(v.HeaderNames)
	} else {
		v.BaseURL = ""
		v.ExtraConfig = nil
	}
	return v
}

// @Summary 列出模型渠道
// @Tags 模型渠道
// @Produce json
// @Param provider query string false "按服务商筛选"
// @Success 200 {object} handler.DataResponse{data=[]channelResponse}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_models"]}
// @Router /model-channels [get]
func (h *ModelChannelHandler) List(c *gin.Context) {
	rows, err := h.svc.Repo.List(c.Request.Context(), c.Query("provider"))
	out := make([]*channelResponse, len(rows))
	for i := range rows {
		out[i] = channelView(c, &rows[i])
	}
	channelData(c, out, err)
}

// @Summary 获取模型渠道
// @Tags 模型渠道
// @Produce json
// @Param id path string true "渠道 ID"
// @Success 200 {object} handler.DataResponse{data=channelResponse}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_models"]}
// @Router /model-channels/{id} [get]
func (h *ModelChannelHandler) Get(c *gin.Context) {
	ch, err := h.svc.Repo.Get(c.Request.Context(), c.Param("id"))
	channelData(c, channelView(c, ch), err)
}
func bindChannel(c *gin.Context, r any) bool {
	if err := c.ShouldBindJSON(r); err != nil {
		_ = c.Error(errors.NewBadRequestError("invalid channel request"))
		return false
	}
	return true
}

// @Summary 创建模型渠道
// @Tags 模型渠道
// @Produce json
// @Accept json
// @Param request body channelRequest true "配置"
// @Success 200 {object} handler.DataResponse{data=channelResponse}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_models"]}
// @Router /model-channels [post]
func (h *ModelChannelHandler) Create(c *gin.Context) {
	var r channelRequest
	if !bindChannel(c, &r) {
		return
	}
	ch := &types.ModelChannel{}
	_ = r.apply(ch)
	err := h.svc.Create(c.Request.Context(), ch)
	channelData(c, channelView(c, ch), err)
}

// @Summary 更新渠道配置
// @Tags 模型渠道
// @Produce json
// @Param id path string true "渠道 ID"
// @Accept json
// @Param request body channelRequest true "配置"
// @Success 200 {object} handler.DataResponse{data=channelResponse}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_models"]}
// @Router /model-channels/{id} [put]
func (h *ModelChannelHandler) Update(c *gin.Context) {
	var r channelRequest
	if !bindChannel(c, &r) {
		return
	}
	ch, err := h.svc.Change(c.Request.Context(), c.Param("id"), r.apply)
	channelData(c, channelView(c, ch), err)
}

// @Summary 删除空渠道
// @Tags 模型渠道
// @Produce json
// @Param id path string true "渠道 ID"
// @Success 200 {object} handler.DataResponse{data=any}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_models"]}
// @Router /model-channels/{id} [delete]
func (h *ModelChannelHandler) Delete(c *gin.Context) {
	channelData(c, nil, h.svc.Delete(c.Request.Context(), c.Param("id")))
}

// @Summary 检查渠道连接
// @Tags 模型渠道
// @Produce json
// @Param id path string true "渠道 ID"
// @Success 200 {object} handler.DataResponse{data=any}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_models"]}
// @Router /model-channels/{id}/test [post]
func (h *ModelChannelHandler) Test(c *gin.Context) {
	channelData(c, nil, h.svc.Test(c.Request.Context(), c.Param("id")))
}

// @Summary 列出渠道模型
// @Tags 模型渠道
// @Produce json
// @Param id path string true "渠道 ID"
// @Success 200 {object} handler.DataResponse{data=channelModelsResponse}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_models"]}
// @Router /model-channels/{id}/models [get]
func (h *ModelChannelHandler) Models(c *gin.Context) {
	ctx := c.Request.Context()
	ch, err := h.svc.Repo.Get(ctx, c.Param("id"))
	if err != nil {
		channelError(c, err)
		return
	}
	rows, err := h.models.ListModelsByChannel(ctx, ch.ID)
	out := dto.NewModelResponses(ctx, rows)
	ch.ModelCount = int64(len(out))
	channelData(c, channelModelsResponse{Channel: channelView(c, ch), Models: out}, err)
}

// @Summary 批量添加模型
// @Tags 模型渠道
// @Produce json
// @Param id path string true "渠道 ID"
// @Accept json
// @Param request body batchRequest true "配置"
// @Success 200 {object} handler.DataResponse{data=[]batchResult}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_models"]}
// @Router /model-channels/{id}/models [post]
func (h *ModelChannelHandler) Batch(c *gin.Context) {
	var r batchRequest
	if !bindChannel(c, &r) {
		return
	}
	ctx := c.Request.Context()
	id := c.Param("id")
	rows := make([]*types.Model, len(r.Models))
	for i, m := range r.Models {
		rows[i] = m.model(id)
	}
	msgs, err := h.models.AddChannelModels(ctx, id, rows)
	if err != nil {
		channelError(c, err)
		return
	}
	out := make([]batchResult, len(rows))
	for i, m := range rows {
		out[i] = batchResult{Index: i, Error: msgs[i]}
		if msgs[i] == "" {
			out[i].Model = dto.NewModelResponse(ctx, m)
		}
	}
	channelData(c, out, nil)
}

// @Summary 轮换共享凭据
// @Tags 模型渠道
// @Produce json
// @Param id path string true "渠道 ID"
// @Accept json
// @Param request body types.ChannelSecrets true "配置"
// @Success 200 {object} handler.DataResponse{data=channelResponse}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_models"]}
// @Router /model-channels/{id}/credentials [put]
func (h *ModelChannelHandler) Credentials(c *gin.Context) {
	var r types.ChannelSecrets
	if c.Request.Method == http.MethodPut && !bindChannel(c, &r) {
		return
	}
	ch, err := h.svc.Change(c.Request.Context(), c.Param("id"), func(ch *types.ModelChannel) error {
		switch c.Param("field") {
		case "api_key":
			ch.Secrets.APIKey = ""
		case "app_secret":
			ch.Secrets.AppSecret = ""
		case "custom_headers":
			ch.Secrets.CustomHeaders = nil
		case "":
			if r.APIKey == "" && r.AppSecret == "" && r.CustomHeaders == nil {
				return errors.NewBadRequestError("empty credentials")
			}
			if r.APIKey != "" {
				ch.Secrets.APIKey = r.APIKey
			}
			if r.AppSecret != "" {
				ch.Secrets.AppSecret = r.AppSecret
			}
			if r.CustomHeaders != nil {
				ch.Secrets.CustomHeaders = r.CustomHeaders
			}
		default:
			return errors.NewBadRequestError("invalid credential")
		}
		return nil
	})
	channelData(c, channelView(c, ch), err)
}

// @Summary 清除共享凭据
// @Tags 模型渠道
// @Produce json
// @Param id path string true "渠道 ID"
// @Param field path string true "api_key、app_secret 或 custom_headers"
// @Success 200 {object} handler.DataResponse{data=channelResponse}
// @Security Bearer
// @Security ApiKeyAuth
// @x-api-key {"scope":"platform","anyOf":["manage_models"]}
// @Router /model-channels/{id}/credentials/{field} [delete]
func (h *ModelChannelHandler) ClearCredential(c *gin.Context) { h.Credentials(c) }
