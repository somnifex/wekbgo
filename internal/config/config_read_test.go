package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestLoadConfigParsesExpandedYAML(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		valid bool
	}{
		{"valid expansion", "127.0.0.9", true},
		{"malformed expansion", "[", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			previousDir := resolvedConfigDir
			t.Cleanup(func() { resolvedConfigDir = previousDir })
			t.Setenv("WEKBGO_TEST_CONFIG_HOST", tc.value)
			t.Setenv("SERVER_HOST", "")
			path := filepath.Join(t.TempDir(), "config.yaml")
			contents := "server:\n  port: 8080\n  host: ${WEKBGO_TEST_CONFIG_HOST}\n" +
				"knowledge_base:\n  chunk_size: 512\n  chunk_overlap: 80\n"
			require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
			viper.AddConfigPath(filepath.Dir(path))

			cfg, err := LoadConfig()
			if !tc.valid {
				var parseErr viper.ConfigParseError
				require.ErrorAs(t, err, &parseErr)
				require.Nil(t, cfg)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, cfg.Server)
			require.Equal(t, tc.value, cfg.Server.Host)
		})
	}
}

func TestSummaryTemplateFormat(t *testing.T) {
	templates, err := loadPromptTemplates("../../config")
	require.NoError(t, err)
	require.NotNil(t, templates)
	templates.GenerateSummary = append(templates.GenerateSummary, PromptTemplate{ID: "plain", Content: "生成纯文本摘要"})
	conv := &ConversationConfig{}
	cfg := &Config{Conversation: conv, PromptTemplates: templates}
	for _, id := range []string{"default_summary", "plain", "default_summary", ""} {
		conv.GenerateSummaryPromptID = id
		backfillConversationDefaults(cfg)
		if id == "default_summary" {
			require.Equal(t, "json", conv.GenerateSummaryOutputFormat)
		} else {
			require.Empty(t, conv.GenerateSummaryOutputFormat)
		}
		if id == "plain" {
			require.Equal(t, "生成纯文本摘要", conv.GenerateSummaryPrompt)
		}
	}
}

func TestStandaloneServerPort(t *testing.T) {
	for _, c := range []struct {
		env  string
		want int
	}{{"", 18081}, {"8080", 8080}} {
		t.Run(c.env, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			previousDir := resolvedConfigDir
			t.Cleanup(func() { resolvedConfigDir = previousDir })
			t.Setenv("SERVER_PORT", c.env)
			viper.AddConfigPath("../../config")
			cfg, err := LoadConfig()
			require.NoError(t, err)
			require.Equal(t, c.want, cfg.Server.Port)
		})
	}
}
