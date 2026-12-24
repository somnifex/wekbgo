package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/config"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type bootstrapSettings struct {
	interfaces.SystemSettingService
	mode string
}

func (s bootstrapSettings) GetString(_ context.Context, key, envName, def string) string {
	if key == "auth.registration_mode" {
		return s.mode
	}
	return def
}
func TestBootstrapClosedRegistration(t *testing.T) {
	h := &AuthHandler{configInfo: &config.Config{Auth: &config.AuthConfig{RegistrationMode: config.AuthRegistrationModeSelfServe}}, systemSettingSvc: bootstrapSettings{mode: config.AuthRegistrationModeClosed}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/auth/register", nil)
	h.Register(c)
	require.Len(t, c.Errors, 1)
	require.Contains(t, c.Errors[0].Error(), "Public registration is disabled")
}

type liteBootstrapService struct {
	interfaces.UserService
	user          *types.User
	registrations int
}

func (s *liteBootstrapService) GetUserByEmail(context.Context, string) (*types.User, error) {
	return s.user, nil
}
func (s *liteBootstrapService) Register(_ context.Context, req *types.RegisterRequest) (*types.User, error) {
	s.registrations++
	s.user = &types.User{ID: "local", Username: req.Username, Email: req.Email, IsActive: true}
	return s.user, nil
}
func (s *liteBootstrapService) GenerateTokens(context.Context, *types.User) (string, string, error) {
	return "test-access", "test-refresh", nil
}
func TestBootstrapLiteRegistration(t *testing.T) {
	oldEdition, oldToken := Edition, liteSetupToken
	t.Cleanup(func() { Edition = oldEdition; SetLiteSetupToken(oldToken) })
	SetLiteSetupToken("desktop-test")
	svc := &liteBootstrapService{}
	h := &AuthHandler{userService: svc}
	setup := func(edition, token string) *gin.Context {
		Edition = edition
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/auth/auto-setup", nil)
		c.Request.Header.Set("X-WeKBGo-Desktop-Token", token)
		h.AutoSetup(c)
		return c
	}
	require.Len(t, setup("server", "desktop-test").Errors, 1)
	require.Len(t, setup("lite", "").Errors, 1)
	require.Nil(t, svc.user)
	for i := 0; i < 2; i++ {
		c := setup("lite", "desktop-test")
		require.Empty(t, c.Errors)
		require.Equal(t, http.StatusOK, c.Writer.Status())
	}
	require.Equal(t, 1, svc.registrations)
}
