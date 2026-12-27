package handler

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDocumentThresholdPresence(t *testing.T) {
	for _, tt := range []struct {
		body      string
		set       bool
		threshold int
	}{
		{`{"config":{}}`, false, 0}, {`{"config":{"update_threshold":null}}`, true, 0}, {`{"config":{"update_threshold":91}}`, true, 91},
	} {
		var req UpdateKnowledgeBaseRequest
		require.NoError(t, json.Unmarshal([]byte(tt.body), &req))
		require.Equal(t, tt.set, req.Config.UpdateThresholdSet)
		if tt.threshold == 0 {
			require.Nil(t, req.Config.UpdateThreshold)
		} else {
			require.Equal(t, tt.threshold, *req.Config.UpdateThreshold)
		}
	}
	var req UpdateKnowledgeBaseRequest
	require.Error(t, json.Unmarshal([]byte(`{"config":{"update_threshold":90.5}}`), &req))
}
