package service

import (
	"context"
	"fmt"
	"github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/models/api"
	"github.com/somnifex/wekbgo/internal/models/providers"
	"github.com/somnifex/wekbgo/internal/models/rerank"
	runtime "github.com/somnifex/wekbgo/internal/models/runtime"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/somnifex/wekbgo/internal/utils"
	"golang.org/x/net/http/httpguts"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type ModelChannelService struct {
	Repo   interfaces.ModelChannelRepository
	models interfaces.ModelRepository
}

func NewModelChannelService(repo interfaces.ModelChannelRepository, models interfaces.ModelRepository) *ModelChannelService {
	return &ModelChannelService{Repo: repo, models: models}
}
func ValidateChannel(c *types.ModelChannel) error {
	c.Name = strings.TrimSpace(c.Name)
	c.BaseURL = strings.TrimSpace(c.BaseURL)
	if c.Status == "" {
		c.Status = "active"
	}
	if c.Name == "" || utf8.RuneCountInString(c.Name) > 255 || (c.Status != "active" && c.Status != "disabled") {
		return errors.NewBadRequestError("invalid channel name or status")
	}
	v, ok := runtime.Get(c.Provider)
	if !ok || c.Source != types.ModelSourceRemote || (c.InterfaceType != "" && c.InterfaceType != "openai") {
		return errors.NewBadRequestError("invalid channel provider or interface")
	}
	if c.BaseURL != "" {
		if err := utils.ValidateURLForSSRF(c.BaseURL); err != nil {
			return errors.NewBadRequestError("invalid or blocked channel URL")
		}
	} else if len(v.DefaultBaseURLs) == 0 {
		return errors.NewBadRequestError("channel URL is required")
	}
	for k := range c.ExtraConfig {
		if types.IsModelExtraField(k) ||
			!slices.ContainsFunc(v.ExtraFields, func(f providers.ExtraField) bool { return f.Key == k && !f.Secret && f.Type != "password" }) {
			return errors.NewBadRequestError("unsupported channel field")
		}
	}
	for _, f := range v.ExtraFields {
		if len(f.ModelTypes) == 0 && f.Required && !f.Secret && f.Type != "password" && strings.TrimSpace(c.ExtraConfig[f.Key]) == "" && f.Default == "" {
			return errors.NewBadRequestError(fmt.Sprintf("channel requires %s", f.Key))
		}
	}
	for k, val := range c.Secrets.CustomHeaders {
		if !httpguts.ValidHeaderFieldName(k) || utils.IsReservedHeader(k) || !httpguts.ValidHeaderFieldValue(val) {
			return errors.NewBadRequestError("invalid or reserved header")
		}
	}
	if (c.Secrets.APIKey != "" || c.Secrets.AppSecret != "" || len(c.Secrets.CustomHeaders) > 0) && utils.GetAESKey() == nil {
		return errors.NewBadRequestError("configure a 32-byte SYSTEM_AES_KEY to save credentials")
	}
	return nil
}
func BindModelChannel(c *types.ModelChannel, m *types.Model) error {
	return bindModelChannel(c, m, false)
}

// A probe can discover a custom embedding model's native width before saving.
func BindChannelForProbe(c *types.ModelChannel, m *types.Model) error {
	return bindModelChannel(c, m, true)
}

func bindModelChannel(c *types.ModelChannel, m *types.Model, probe bool) error {
	m.Name = strings.TrimSpace(m.Name)
	if m.Name == "" || utf8.RuneCountInString(m.Name) > 255 || utf8.RuneCountInString(m.DisplayName) > 255 {
		return fmt.Errorf("invalid model name")
	}
	m.BindChannel(c)
	v, ok := runtime.Get(c.Provider)
	if c.Source != types.ModelSourceRemote || !ok || !v.SupportsType(m.Type) {
		return fmt.Errorf("channel does not support %s", m.Type)
	}
	if c.BaseURL == "" && v.GetDefaultURL(m.Type) == "" {
		return fmt.Errorf("missing channel URL")
	}
	for _, f := range v.ExtraFields {
		if len(f.ModelTypes) > 0 && !slices.Contains(f.ModelTypes, m.Type) {
			delete(m.Parameters.ExtraConfig, f.Key)
			continue
		}
		if f.Required && !f.Secret && f.Type != "password" && m.Parameters.ExtraConfig[f.Key] == "" && f.Default == "" {
			return fmt.Errorf("channel requires %s", f.Key)
		}
	}
	if m.Type == types.ModelTypeEmbedding && m.Parameters.EmbeddingParameters.Dimension == 0 {
		if spec, found := v.FindModel(m.Name, m.Type); found {
			m.Parameters.EmbeddingParameters.Dimension = spec.Dimension
		}
	}
	if m.Type == types.ModelTypeEmbedding && m.Parameters.EmbeddingParameters.Dimension == 0 && !probe {
		return fmt.Errorf("embedding dimension is required")
	}
	if m.Parameters.EmbeddingParameters.Dimension < 0 || m.Parameters.MaxConcurrency < 0 || m.Parameters.ContextWindow < 0 || m.Parameters.MaxOutputTokens < 0 {
		return fmt.Errorf("invalid model limits")
	}
	return runtime.ValidateRow(m.Name, m.Type, &m.Parameters)
}
func (s *ModelChannelService) Create(ctx context.Context, c *types.ModelChannel) error {
	if err := ValidateChannel(c); err != nil {
		return err
	}
	exists, err := s.Repo.ExistsByName(ctx, c.Name, "")
	if err != nil {
		return err
	}
	if exists {
		return errors.NewConflictError("channel name already exists")
	}
	return s.Repo.Create(ctx, c)
}
func (s *ModelChannelService) Change(ctx context.Context, id string, change func(*types.ModelChannel) error) (*types.ModelChannel, error) {
	var result *types.ModelChannel
	err := s.Repo.WithLock(ctx, id, func(c *types.ModelChannel, repo interfaces.ModelChannelRepository, models interfaces.ModelRepository) error {
		if c.IsBuiltin && !types.IsSystemAdminFromContext(ctx) {
			return errors.NewForbiddenError("only system administrators can update builtin channels")
		}
		if err := change(c); err != nil {
			return err
		}
		if err := ValidateChannel(c); err != nil {
			return err
		}
		exists, err := repo.ExistsByName(ctx, c.Name, c.ID)
		if err != nil {
			return err
		}
		if exists {
			return errors.NewConflictError("channel name already exists")
		}
		rows, err := models.ListByChannel(ctx, id)
		if err != nil {
			return err
		}
		// All rows must belong to the same signing group as the first.
		for _, m := range rows {
			if err := checkSignedRerankChannelMix(c, rows[:1], m.Type); err != nil {
				return errors.NewConflictError(m.Name + ": " + err.Error())
			}
			if err := BindModelChannel(c, m); err != nil {
				return errors.NewConflictError(m.Name + ": " + err.Error())
			}
		}
		c.ManagedBy = ""
		c.ModelCount = int64(len(rows))
		result = c
		return repo.Update(ctx, c)
	})
	return result, err
}
func (s *ModelChannelService) Delete(ctx context.Context, id string) error {
	return s.Repo.WithLock(ctx, id, func(c *types.ModelChannel, repo interfaces.ModelChannelRepository, models interfaces.ModelRepository) error {
		if c.IsBuiltin {
			return errors.NewForbiddenError("builtin channel")
		}
		rows, err := models.ListByChannel(ctx, id)
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			return errors.NewConflictError("channel still has models").WithDetails(map[string]int{"model_count": len(rows)})
		}
		return repo.Delete(ctx, id)
	})
}

// Test checks the model list or probes a dedicated rerank endpoint.
func (s *ModelChannelService) Test(ctx context.Context, id string) error {
	c, err := s.Repo.Get(ctx, id)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	v, ok := runtime.Get(c.Provider)
	if !ok || len(v.ModelTypes) == 0 {
		return errors.NewBadRequestError("unknown provider")
	}
	if isSignedRerankChannel(c, v.Definition) {
		return testSignedRerankChannel(ctx, c, v.Definition)
	}
	base := c.BaseURL
	if base == "" {
		base = defaultChannelTestBaseURL(v.Definition)
	}
	if utils.ValidateURLForSSRF(base) != nil {
		return errors.NewBadRequestError("invalid or blocked channel URL")
	}
	targetURL, protocol := buildChannelTestRequest(c, v.Definition, base)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return errors.NewBadRequestError("invalid channel URL")
	}
	for k, val := range v.Headers {
		req.Header.Set(k, val)
	}
	if protocol == api.APIAnthropicMessages {
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	v.AuthFunc(protocol, api.Credentials{APIKey: c.Secrets.APIKey})(req, nil)
	utils.ApplyCustomHeaders(req, c.Secrets.CustomHeaders)
	client := utils.NewSSRFSafeHTTPClient(utils.DefaultSSRFSafeHTTPClientConfig())
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return errors.NewBadRequestError("channel unavailable")
	}
	defer resp.Body.Close()
	// Standalone rerank servers may only implement POST /rerank.
	if c.Status == "active" && c.ModelCount > 0 && (resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed) {
		rows, err := s.models.ListByChannel(ctx, id)
		if err != nil {
			return err
		}
		if len(rows) > 0 && !slices.ContainsFunc(rows, func(m *types.Model) bool { return m.Type != types.ModelTypeRerank }) {
			return probeRerankChannel(ctx, c, rows[0], v.Definition)
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.NewBadRequestError(fmt.Sprintf("GET /models: HTTP %d", resp.StatusCode))
	}
	return nil
}

func isSignedRerankChannel(c *types.ModelChannel, v *providers.Definition) bool {
	if v == nil || (v.RerankAPI != api.RerankTencentLKEAP && v.RerankAPI != api.RerankVolcengineKnowledge) {
		return false
	}
	if strings.TrimSpace(c.Secrets.AppSecret) != "" {
		return true
	}
	rerankBase := strings.TrimRight(v.DefaultBaseURLs[types.ModelTypeRerank], "/")
	return rerankBase != "" && strings.HasPrefix(strings.TrimRight(c.BaseURL, "/"), rerankBase)
}

func testSignedRerankChannel(ctx context.Context, c *types.ModelChannel, v *providers.Definition) error {
	probeModel := "lke-reranker-base"
	if v.RerankAPI == api.RerankVolcengineKnowledge {
		probeModel = "doubao-seed-rerank"
	}
	return probeRerankChannel(ctx, c, &types.Model{Name: probeModel, Type: types.ModelTypeRerank}, v)
}

func probeRerankChannel(ctx context.Context, c *types.ModelChannel, m *types.Model, v *providers.Definition) error {
	m.BindChannel(c)
	if m.Parameters.BaseURL == "" {
		m.Parameters.BaseURL = v.GetDefaultURL(types.ModelTypeRerank)
	}
	if m.Parameters.BaseURL != "" && utils.ValidateURLForSSRF(m.Parameters.BaseURL) != nil {
		return errors.NewBadRequestError("invalid or blocked channel URL")
	}
	r, err := rerank.NewReranker(rerank.ConfigFromModel(m, c.Secrets.AppSecret))
	if err != nil {
		return errors.NewBadRequestError(err.Error())
	}
	results, err := r.Rerank(ctx, "ping", []string{"ping"})
	if err != nil {
		return errors.NewBadRequestError(err.Error())
	}
	if len(results) == 0 {
		return errors.NewBadRequestError("empty rerank response")
	}
	return nil
}

func defaultChannelTestBaseURL(v *providers.Definition) string {
	if u := v.DefaultBaseURLs[types.ModelTypeKnowledgeQA]; u != "" {
		return u
	}
	for _, mt := range v.ModelTypes {
		if u := v.DefaultBaseURLs[mt]; u != "" {
			return u
		}
	}
	return v.GetDefaultURL(v.ModelTypes[0])
}

func buildChannelTestRequest(c *types.ModelChannel, v *providers.Definition, base string) (string, api.API) {
	trimmed := strings.TrimRight(base, "/")
	protocol := v.API
	if strings.HasSuffix(strings.ToLower(trimmed), "/anthropic") {
		protocol = api.APIAnthropicMessages
	} else if v.ID == providers.GeminiID && strings.HasSuffix(strings.ToLower(trimmed), "/openai") {
		protocol = api.APIOpenAICompletions
	}
	if v.ID == providers.AzureOpenaiID {
		apiVersion := strings.TrimSpace(c.ExtraConfig["api_version"])
		if apiVersion != "" {
			root := trimmed
			if !strings.HasSuffix(strings.ToLower(root), "/openai") {
				root += "/openai"
			}
			return root + "/models?api-version=" + url.QueryEscape(apiVersion), protocol
		}
		if !strings.HasSuffix(strings.ToLower(trimmed), "/openai/v1") {
			trimmed += "/openai/v1"
		}
		return trimmed + "/models", protocol
	}
	return trimmed + "/models", protocol
}
