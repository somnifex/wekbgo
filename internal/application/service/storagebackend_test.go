package service

import (
	"context"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type storageInstanceRepo struct {
	interfaces.StorageBackendRepository
	rows map[string]*types.StorageBackend
}

func (r *storageInstanceRepo) GetByID(_ context.Context, id string) (*types.StorageBackend, error) {
	row := r.rows[id]
	if row == nil {
		return nil, nil
	}
	return row, nil
}

func TestStorageResolutionRequiresAnActiveOwnedInstance(t *testing.T) {
	defaultID := "default"
	repo := &storageInstanceRepo{rows: map[string]*types.StorageBackend{
		defaultID:    {ID: defaultID, Provider: "local", Status: types.StorageBackendStatusActive},
		"other":      {ID: "other", Provider: "local", Status: types.StorageBackendStatusActive},
		"incomplete": {ID: "incomplete", Provider: "minio", Status: types.StorageBackendStatusActive},
		"disabled":   {ID: "disabled", Provider: "local", Status: types.StorageBackendStatusDisabled},
	}}
	resolver := NewStorageBackendService(repo, defaultStorageDB(t, defaultID))
	got, err := resolver.ResolveBackend(context.Background(), "", "")
	require.NoError(t, err)
	require.Equal(t, defaultID, got.ID)
	// 创建可以解析默认实例，文件访问必须已有绑定。
	svc, _, err := resolver.ResolveFileService(context.Background(), "", "local", t.TempDir())
	require.Error(t, err)
	require.Nil(t, svc)

	for _, tc := range []struct {
		name         string
		id, provider string
	}{
		{name: "缺少连接参数", id: "incomplete"},
		{name: "已禁用实例", id: "disabled"},
		{name: "不存在实例", id: "missing"},
		{name: "提供商不匹配", id: defaultID, provider: "s3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend, err := resolver.ResolveBackend(context.Background(), tc.id, tc.provider)
			require.Error(t, err)
			require.Nil(t, backend)
			fileService, _, err := resolver.ResolveFileService(context.Background(), tc.id, tc.provider, t.TempDir())
			require.Error(t, err)
			require.Nil(t, fileService)
		})
	}
}

func TestEnvironmentStorageRotatesCredentialsWithoutChangingDestination(t *testing.T) {
	t.Setenv("STORAGE_TYPE", "s3")
	t.Setenv("S3_ENDPOINT", "https://storage.example.com")
	t.Setenv("S3_REGION", "test-region")
	t.Setenv("S3_BUCKET_NAME", "original-bucket")
	t.Setenv("S3_PATH_PREFIX", "documents/")
	t.Setenv("S3_ACCESS_KEY", "old-access")
	t.Setenv("S3_SECRET_KEY", "old-secret")

	stored := types.StorageBackendFromEnvironment()
	stored.ID = "environment"
	repo := &storageInstanceRepo{rows: map[string]*types.StorageBackend{stored.ID: stored}}
	resolver := NewStorageBackendService(repo, defaultStorageDB(t, stored.ID))
	t.Setenv("S3_ACCESS_KEY", "rotated-access")
	t.Setenv("S3_SECRET_KEY", "rotated-secret")

	got, err := resolver.ResolveBackend(context.Background(), "", "")
	require.NoError(t, err)
	require.Equal(t, "rotated-access", got.Config.AccessKeyID)
	require.Equal(t, "rotated-secret", got.Config.SecretAccessKey)
	require.Equal(t, "old-secret", stored.Config.SecretAccessKey)

	t.Setenv("S3_BUCKET_NAME", "different-bucket")
	got, err = resolver.ResolveBackend(context.Background(), "", "")
	require.ErrorContains(t, err, "location changed")
	require.Nil(t, got)
}

func defaultStorageDB(t *testing.T, id string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	require.NoError(t, db.Exec("CREATE TABLE storage_backends(id text primary key,is_default bool,deleted_at datetime)").Error)
	require.NoError(t, db.Exec("INSERT INTO storage_backends VALUES (?,1,NULL)", id).Error)
	return db
}
