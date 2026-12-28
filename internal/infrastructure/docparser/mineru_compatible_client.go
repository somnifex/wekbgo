package docparser

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/models/chat"
	"github.com/somnifex/wekbgo/internal/models/limiter"
	modelruntime "github.com/somnifex/wekbgo/internal/models/runtime"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

const MinerUCompatibleEngineName = "mineru_compatible"

var errMCIncomplete = errors.New("MinerU 响应为空或被截断")
var errMCTruncated = fmt.Errorf("%w (length)", errMCIncomplete)
var errMCTransient = errors.New("MinerU 服务暂时不可用")

type mcEngine struct {
	models   interfaces.ModelService
	meter    api.Meter
	settings func(context.Context) *types.MinerUCompatibleConfig
}

// 在启动后台任务前注入模型服务。解析时只信任系统设置，不从文档覆盖项读取模型或凭证。
func NewMinerUCompatibleEngine(models interfaces.ModelService, meter api.Meter, settings func(context.Context) *types.MinerUCompatibleConfig) EngineRegistration {
	return mcEngine{models, meter, settings}
}

func (mcEngine) Name() string        { return MinerUCompatibleEngineName }
func (mcEngine) Description() string { return "MinerU Compatible" }
func enabled(flag *bool) bool        { return flag == nil || *flag }
func (e mcEngine) CheckAvailable(_ bool, o map[string]string) (bool, string) {
	if len(e.FileTypes(false)) == 0 {
		return false, "缺少 poppler-utils 或 ImageMagick"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	id, ok := o[MinerUCompatibleEngineName]
	cfg := &types.MinerUCompatibleConfig{ModelID: id}
	if !ok {
		cfg = e.settings(ctx)
	}
	if _, err := e.reader(ctx, cfg); err != nil {
		return false, err.Error()
	}
	return true, ""
}

func (e mcEngine) NewReader(ctx context.Context, _ ReaderDeps) (interfaces.DocReader, error) {
	return e.reader(ctx, e.settings(ctx))
}

func ValidateMinerUCompatible(ctx context.Context, models interfaces.ModelService, cfg *types.MinerUCompatibleConfig) error {
	_, err := (mcEngine{models: models}).reader(ctx, cfg)
	return err
}

type mcReader struct {
	config   types.MinerUCompatibleConfig
	endpoint api.Endpoint
	url      string
	limit    int
}

func (e mcEngine) reader(ctx context.Context, cfg *types.MinerUCompatibleConfig) (*mcReader, error) {
	if cfg == nil || strings.TrimSpace(cfg.ModelID) == "" || e.models == nil {
		return nil, errors.New("请为 MinerU Compatible 选择视觉模型")
	}
	m, err := e.models.GetModelByID(ctx, cfg.ModelID)
	if err != nil || m == nil || !m.SupportsType(types.ModelTypeVLLM) {
		return nil, errors.New("MinerU 视觉模型或渠道不可用")
	}
	c := chat.ConfigFromModel(m)
	target, err := MinerUCompatibleEndpoint(c.BaseURL)
	if err != nil {
		return nil, err
	}
	r, err := chat.Resolve(c)
	if err != nil || r.API != api.APIOpenAICompletions {
		return nil, errors.New("需要 OpenAI Chat Completions 协议")
	}
	c.Billing.Meter = e.meter
	ep, err := r.Endpoint(m.Type, modelruntime.Connection{ModelID: c.ModelID, Billing: c.Billing, Credentials: api.Credentials{APIKey: c.APIKey}, Headers: c.CustomHeaders, Extra: c.ExtraConfig})
	if err != nil || ep.Model == "" {
		return nil, errors.New("MinerU 模型连接配置无效")
	}
	// 仅在服务商没有指定完整请求地址时使用通用路径，保留模型运行时添加的查询参数。
	if ep.URL == "" {
		ep.URL = target
	}
	target = ep.Resolve("")
	client := *api.HTTPClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	ep.Client = &client
	return &mcReader{*cfg, ep, target, c.MaxConcurrency}, nil
}

func MinerUCompatibleEndpoint(raw string) (string, error) {
	u, e := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if e != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return "", errors.New("模型服务地址无效")
	}
	if u.Path == "" {
		return u.String() + "/v1/chat/completions", nil
	}
	if strings.HasSuffix(u.Path, "/chat/completions") {
		return u.String(), nil
	}
	return u.String() + "/chat/completions", nil
}

const mcText = "\nText Recognition:"
const mcDetect = "\nLayout Detection:"

func (c *mcReader) predict(ctx context.Context, img image.Image, prompt string) (string, error) {
	return c.predictBudget(ctx, img, prompt, 4096)
}

func (c *mcReader) predictBudget(ctx context.Context, img image.Image, prompt string, budget int) (string, error) {
	release := limiter.GateNamedN(ctx, c.endpoint.ModelID, c.endpoint.Model, c.limit)
	defer release()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	// 避免正方形区域与固定大小的版面输入混淆。
	if prompt != mcDetect && img.Bounds().Dx() == 1036 && img.Bounds().Dy() == 1036 {
		img = mcResize(img, 1008, 1008)
	}
	var pngData bytes.Buffer
	if e := png.Encode(&pngData, img); e != nil {
		return "", e
	}
	if pngData.Len() > 20<<20 {
		return "", errors.New("推理图片超过预算")
	}
	parts := []any{
		map[string]any{"type": "image_url", "image_url": map[string]string{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngData.Bytes())}},
		map[string]string{"type": "text", "text": prompt},
	}
	body := map[string]any{
		"model": c.endpoint.Model, "temperature": 0, "skip_special_tokens": false, "max_tokens": budget,
		"messages": []any{
			map[string]string{"role": "system", "content": "You are a helpful assistant."},
			map[string]any{"role": "user", "content": parts},
		},
	}
	var result struct {
		Error   any
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct{ Content, Refusal string }
		}
	}
	ctx, cancel := context.WithTimeout(types.WithLLMCallMetadata(ctx, "mineru_compatible", ""), 120*time.Second)
	defer cancel()
	if err := c.endpoint.PostJSON(ctx, c.url, body, &result); err != nil {
		var status *api.HTTPError
		var transport *api.TransportError
		if errors.As(err, &status) {
			if status.StatusCode == 429 || status.StatusCode == 408 || status.StatusCode >= 500 {
				return "", &mcHTTPFailure{status.StatusCode, status.RetryAfter()}
			}
			return "", fmt.Errorf("MinerU HTTP %d", status.StatusCode)
		}
		if errors.As(err, &transport) || ctx.Err() != nil {
			return "", errMCTransient
		}
		return "", errors.New("MinerU 请求被拒绝或响应无效，请检查模型配置和额度")
	}
	if result.Error != nil || len(result.Choices) != 1 {
		return "", errors.New("MinerU 响应结构无效")
	}
	choice := result.Choices[0]
	if choice.Message.Refusal != "" || len(choice.Message.Content) > 1<<20 {
		return "", errors.New("MinerU 请求被拒绝或响应超限")
	}
	if choice.Finish == "length" || choice.Finish == "max_tokens" || choice.Finish == "max_output_tokens" {
		return "", errMCTruncated
	}
	if choice.Finish == "stop" && strings.TrimSpace(choice.Message.Content) == "" {
		return "", errMCIncomplete
	}
	if choice.Finish != "stop" {
		return "", errors.New("MinerU 响应未正常结束")
	}
	return choice.Message.Content, nil
}
