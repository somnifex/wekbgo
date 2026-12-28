package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestParserCheckWithOnlyMinerUCompatible(t *testing.T) {
	h := SystemHandler{settings: docReaderSettings{}}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("POST", "/system/parser-engines/check", strings.NewReader(`{"mineru_compatible":{"model_id":"local"}}`))
	h.CheckParserEngines(c)
	require.Equal(t, 200, rec.Code)
	require.Contains(t, rec.Body.String(), `"code":0`)
}

type parserSettingStore struct {
	docReaderSettings
	row *types.SystemSetting
}

func (s *parserSettingStore) Get(context.Context, string) (*types.SystemSetting, error) {
	return s.row, nil
}
func (s *parserSettingStore) Upsert(_ context.Context, row *types.SystemSetting) error {
	s.row = row
	return nil
}

func TestUpdateMinerUCompatibleOnly(t *testing.T) {
	store := &parserSettingStore{row: &types.SystemSetting{Value: []byte(`{"mineru_api_key":"other-engine-key","mineru_cloud_language":"fr","mineru_compatible":{"model_id":"old"}}`)}}
	h := SystemHandler{settings: store}
	update := func(body string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("PUT", "/system/admin/parser-config", strings.NewReader(body))
		h.UpdateParserConfig(c)
		return c
	}
	original := store.row
	for _, body := range []string{`null`, `{"mineru_compatible":null}`, `{"mineru_compatible":{"enable_table":42}}`} {
		require.NotEmpty(t, update(body).Errors)
		require.Same(t, original, store.row)
	}
	c := update(`{"mineru_compatible":{"model_id":"","enable_table":false}}`)
	require.Empty(t, c.Errors)
	require.Equal(t, 200, c.Writer.Status())
	var saved types.ParserEngineConfig
	require.NoError(t, json.Unmarshal(store.row.Value, &saved))
	require.Equal(t, "fr", saved.MinerUCloudLanguage)
	require.Equal(t, "other-engine-key", saved.MinerUAPIKey)
	require.NotNil(t, saved.MinerUCompatible)
	require.Empty(t, saved.MinerUCompatible.ModelID)
	require.NotNil(t, saved.MinerUCompatible.EnableTable)
	require.False(t, *saved.MinerUCompatible.EnableTable)
}
