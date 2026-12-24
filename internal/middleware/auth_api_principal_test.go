package middleware

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

func TestSignedIdentityBoundToKey(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		sub, aud string
		ttl      time.Duration
		valid    bool
	}{{"u", "1", time.Minute, true}, {"u", "2", time.Minute, false}, {"", "1", time.Minute, false}, {"u", "1", -time.Minute, false}, {"u", "1", 6 * time.Minute, false}} {
		now := time.Now()
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": tc.sub, "aud": "wekbgo:application:" + tc.aud, "iat": now.Unix(), "exp": now.Add(tc.ttl).Unix()}).SignedString([]byte(secret))
		require.NoError(t, err)
		id, err := verifyExternalUserJWT(token, secret, "1")
		require.Equal(t, tc.valid, err == nil)
		if tc.valid {
			require.Equal(t, tc.sub, id)
		}
	}
}

func TestExternalIdentityTokenLifetime(t *testing.T) {
	now := time.Now()
	const secret = "0123456789abcdef0123456789abcdef"
	for _, iat := range []int64{0, now.Add(-time.Hour).Unix(), now.Add(time.Minute).Unix()} {
		claims := jwt.MapClaims{"aud": "wekbgo:application:1", "sub": "ext", "exp": now.Add(time.Minute).Unix()}
		if iat > 0 {
			claims["iat"] = iat
		}
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
		require.NoError(t, err)
		_, err = verifyExternalUserJWT(token, secret, "1")
		require.Error(t, err)
	}
}
