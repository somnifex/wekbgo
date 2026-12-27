package runtime_test

import (
	"os"
	"path/filepath"
	"testing"

	modelruntime "github.com/somnifex/wekbgo/internal/models/runtime"
	"github.com/stretchr/testify/require"
)

func TestCatalogDefaultsAndDeployment(t *testing.T) {
	rt := modelruntime.New()
	require.NotEmpty(t, rt.List())
	for _, v := range rt.List() {
		require.Empty(t, v.Models(), v.ID)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "models.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"providers":{"openai":{"base_url":"https://relay.example/v1","models":[{"id":"gpt-5"}],"model_overrides":{"manual":{"reasoning":true}}}}}`), 0600))
	for _, env := range []string{"", path} {
		t.Setenv("MODELS_CONFIG", env)
		require.NoError(t, rt.Initialize(dir))
		for _, name := range []string{"gpt-5", "manual", "gpt-5-custom"} {
			resolved, err := rt.Resolve(modelruntime.Ref{Provider: "openai", Model: name})
			require.NoError(t, err)
			require.False(t, resolved.Cataloged)
			require.Equal(t, "https://relay.example/v1", resolved.BaseURL)
		}
	}
}
