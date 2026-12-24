package config

import "testing"

func TestApplyAuthDefaultsRegistration(t *testing.T) {
	for _, tc := range []struct{ mode, disable, want string }{
		{"", "", "self_serve"}, {"closed", "false", "closed"}, {"self_serve", "true", "closed"}, {"self_serve", "0", "self_serve"},
	} {
		t.Setenv("DISABLE_REGISTRATION", tc.disable)
		cfg := &Config{Auth: &AuthConfig{RegistrationMode: tc.mode}}
		applyAuthDefaults(cfg)
		if cfg.Auth.RegistrationMode != tc.want {
			t.Fatalf("%+v: %q", tc, cfg.Auth.RegistrationMode)
		}
	}
}
func TestApplyAuthDefaults_ComplexPasswordEnabledEnv(t *testing.T) {
	t.Run("1 enables via ParseBool", func(t *testing.T) {
		t.Setenv("WEKBGO_AUTH_COMPLEX_PASSWORD_ENABLED", "1")
		cfg := &Config{Auth: &AuthConfig{}}
		applyAuthDefaults(cfg)
		if !cfg.Auth.ComplexPasswordEnabled {
			t.Fatal("WEKBGO_AUTH_COMPLEX_PASSWORD_ENABLED=1 should enable complex passwords")
		}
	})
	t.Run("false disables", func(t *testing.T) {
		t.Setenv("WEKBGO_AUTH_COMPLEX_PASSWORD_ENABLED", "false")
		cfg := &Config{Auth: &AuthConfig{ComplexPasswordEnabled: true}}
		applyAuthDefaults(cfg)
		if cfg.Auth.ComplexPasswordEnabled {
			t.Fatal("WEKBGO_AUTH_COMPLEX_PASSWORD_ENABLED=false should disable complex passwords")
		}
	})
	t.Run("unset leaves yaml", func(t *testing.T) {
		t.Setenv("WEKBGO_AUTH_COMPLEX_PASSWORD_ENABLED", "")
		cfg := &Config{Auth: &AuthConfig{ComplexPasswordEnabled: true}}
		applyAuthDefaults(cfg)
		if !cfg.Auth.ComplexPasswordEnabled {
			t.Fatal("empty env should leave YAML complex-password flag untouched")
		}
	})
}
