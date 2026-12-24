package file

import (
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestMinIOFactoryDoesNotReadProcessEnvironment(t *testing.T) {
	t.Setenv("MINIO_ENDPOINT", "minio.internal:9000")
	t.Setenv("MINIO_ACCESS_KEY_ID", "process-key")
	t.Setenv("MINIO_SECRET_ACCESS_KEY", "process-secret")
	service, provider, err := NewFileServiceFromStorageConfig("minio", &types.StorageEngineConfig{MinIO: &types.MinIOEngineConfig{
		BucketName: "kb-files",
	}}, "/tmp/kbgo-files")
	require.Error(t, err)
	require.Nil(t, service)
	require.Equal(t, "minio", provider)
}

func TestLocalFactoryRejectsPathPrefixOutsideBase(t *testing.T) {
	service, provider, err := NewFileServiceFromStorageConfig("local", &types.StorageEngineConfig{Local: &types.LocalEngineConfig{PathPrefix: "../outside"}}, "/tmp/kbgo-files")
	require.Error(t, err)
	require.Nil(t, service)
	require.Equal(t, "local", provider)
}
