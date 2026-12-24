package utils

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSignFileURL_RoundTrip(t *testing.T) {
	t.Setenv("SYSTEM_SIGNING_KEY", "")
	t.Setenv("SYSTEM_AES_KEY", "weknora-test-aes-key-32bytes!!!")

	baseURL := "https://wekbgo.example.com"
	filePath := "local://1/abc/img.png"

	signed, err := SignFileURL(baseURL, filePath, 1*time.Hour)
	require.NoError(t, err)
	assert.Contains(t, signed, "https://wekbgo.example.com/api/v1/files/presigned")
	assert.Contains(t, signed, "file_path=")
	assert.Contains(t, signed, "sig=")
}

func TestSignFileURL_NoKey(t *testing.T) {
	t.Setenv("SYSTEM_SIGNING_KEY", "")
	t.Setenv("SYSTEM_AES_KEY", "")

	_, err := SignFileURL("https://example.com", "local://1/img.png", 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SYSTEM_AES_KEY")
}

func TestVerifyFileURLSig_Valid(t *testing.T) {
	t.Setenv("SYSTEM_SIGNING_KEY", "")
	t.Setenv("SYSTEM_AES_KEY", "weknora-test-aes-key-32bytes!!!")

	filePath := "local://42/knowledge/img.jpg"
	key := getPresignKey()
	require.NotNil(t, key)

	expires := time.Now().Add(1 * time.Hour).Unix()
	sig := signPayload(key, filePath, expires)

	assert.True(t, VerifyFileURLSig(filePath, strconv.FormatInt(expires, 10), sig))
}

func TestVerifyFileURLSig_Expired(t *testing.T) {
	t.Setenv("SYSTEM_SIGNING_KEY", "")
	t.Setenv("SYSTEM_AES_KEY", "weknora-test-aes-key-32bytes!!!")

	filePath := "local://1/img.png"
	key := getPresignKey()
	require.NotNil(t, key)

	expires := time.Now().Add(-1 * time.Hour).Unix() // already expired
	sig := signPayload(key, filePath, expires)

	assert.False(t, VerifyFileURLSig(filePath, strconv.FormatInt(expires, 10), sig))
}

func TestVerifyFileURLSig_Tampered(t *testing.T) {
	t.Setenv("SYSTEM_SIGNING_KEY", "")
	t.Setenv("SYSTEM_AES_KEY", "weknora-test-aes-key-32bytes!!!")

	filePath := "local://1/img.png"
	key := getPresignKey()
	require.NotNil(t, key)

	expires := time.Now().Add(1 * time.Hour).Unix()
	sig := signPayload(key, filePath, expires)
	expiresStr := strconv.FormatInt(expires, 10)

	// Tamper with file path
	assert.False(t, VerifyFileURLSig("local://1/other.png", expiresStr, sig))
	assert.False(t, VerifyFileURLSig(filePath, "9999999999", sig))
	// Tamper with signature
	assert.False(t, VerifyFileURLSig(filePath, expiresStr, "deadbeef"))
}

func TestVerifyFileURLSig_NoKey(t *testing.T) {
	t.Setenv("SYSTEM_SIGNING_KEY", "")
	t.Setenv("SYSTEM_AES_KEY", "")

	assert.False(t, VerifyFileURLSig("local://1/img.png", "99999999999", "abc"))
}

func TestValidateKBScopedStoragePath(t *testing.T) {
	assert.NoError(t, ValidateKBScopedStoragePath("local://42/knowledge/file.pdf"))
	assert.Error(t, ValidateKBScopedStoragePath("local://../knowledge/file.pdf"))
	assert.Error(t, ValidateKBScopedStoragePath("local://example.txt"))
}

func TestSystemHMACKeyConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, signingKey, aesKey, want string
	}{
		{
			"signing key takes precedence", "test-signing-key-32-bytes-long!!!!", "legacy-aes-key-32-bytes-long!!!!!",
			"test-signing-key-32-bytes-long!!!!",
		},
		{"legacy fallback", "", "legacy-aes-key-32-bytes-long!!!!!", "legacy-aes-key-32-bytes-long!!!!!"},
		{"invalid explicit key fails closed", "short", "legacy-aes-key-32-bytes-long!!!!!", ""},
		{"no keys", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SYSTEM_SIGNING_KEY", tc.signingKey)
			t.Setenv("SYSTEM_AES_KEY", tc.aesKey)
			require.Equal(t, tc.want, string(SystemHMACKey()))
		})
	}
}
