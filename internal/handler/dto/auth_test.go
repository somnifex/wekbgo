package dto

import (
	"encoding/json"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestLoginResponsesOnlyExposeAccountAndTokens(t *testing.T) {
	u := &types.User{ID: "u", Username: "first"}
	for _, resp := range []any{NewAuthLoginResponse(&types.LoginResponse{Success: true, Token: "t", RefreshToken: "r", User: u}), NewAuthOIDCCallbackResponse(&types.OIDCCallbackResponse{Success: true, Token: "t", RefreshToken: "r", User: u})} {
		data, err := json.Marshal(resp)
		require.NoError(t, err)
		var actual map[string]any
		require.NoError(t, json.Unmarshal(data, &actual))
		require.Len(t, actual, 4)
		require.Equal(t, "u", actual["user"].(map[string]any)["id"])
		require.Equal(t, "t", actual["token"])
		require.Equal(t, "r", actual["refresh_token"])
		require.NotContains(t, actual["user"], "password")
	}
}
