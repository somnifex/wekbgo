package service

import (
	"context"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type storageInstanceRepo struct {
	interfaces.StorageBackendRepository
	rows map[string]*types.StorageBackend
}

func (r *storageInstanceRepo) GetByID(_ context.Context, tenantID uint64, id string) (*types.StorageBackend, error) {
	row := r.rows[id]
	if row == nil || row.TenantID != tenantID {
		return nil, nil
	}
	return row, nil
}

func TestStorageResolutionRequiresAnActiveOwnedInstance(t *testing.T) {
	defaultID := "default"
	repo := &storageInstanceRepo{rows: map[string]*types.StorageBackend{
		defaultID:    {ID: defaultID, TenantID: 7, Provider: "local", Status: types.StorageBackendStatusActive},
		"other":      {ID: "other", TenantID: 8, Provider: "local", Status: types.StorageBackendStatusActive},
		"incomplete": {ID: "incomplete", TenantID: 7, Provider: "minio", Status: types.StorageBackendStatusActive},
		"disabled":   {ID: "disabled", TenantID: 7, Provider: "local", Status: types.StorageBackendStatusDisabled},
	}}
	resolver := NewStorageBackendService(repo, nil)
	owner := &types.Tenant{ID: 7, DefaultStorageBackendID: &defaultID}
	got, err := resolver.ResolveBackend(context.Background(), owner, "", "")
	require.NoError(t, err)
	require.Equal(t, defaultID, got.ID)
	// 创建可以解析默认实例，文件访问必须已有绑定。
	svc, _, err := resolver.ResolveFileService(context.Background(), owner, "", "local", t.TempDir())
	require.Error(t, err)
	require.Nil(t, svc)

	for _, tc := range []struct {
		name         string
		tenant       *types.Tenant
		id, provider string
	}{
		{name: "缺少租户"},
		{name: "缺少默认实例", tenant: &types.Tenant{ID: 7}},
		{name: "跨租户实例", tenant: owner, id: "other"},
		{name: "缺少连接参数", tenant: owner, id: "incomplete"},
		{name: "已禁用实例", tenant: owner, id: "disabled"},
		{name: "不存在实例", tenant: owner, id: "missing"},
		{name: "提供商不匹配", tenant: owner, id: defaultID, provider: "s3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend, err := resolver.ResolveBackend(context.Background(), tc.tenant, tc.id, tc.provider)
			require.Error(t, err)
			require.Nil(t, backend)
			fileService, _, err := resolver.ResolveFileService(context.Background(), tc.tenant, tc.id, tc.provider, t.TempDir())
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

	stored := types.StorageBackendFromEnvironment(7)
	stored.ID = "environment"
	repo := &storageInstanceRepo{rows: map[string]*types.StorageBackend{stored.ID: stored}}
	resolver := NewStorageBackendService(repo, nil)
	owner := &types.Tenant{ID: 7, DefaultStorageBackendID: &stored.ID}
	t.Setenv("S3_ACCESS_KEY", "rotated-access")
	t.Setenv("S3_SECRET_KEY", "rotated-secret")

	got, err := resolver.ResolveBackend(context.Background(), owner, "", "")
	require.NoError(t, err)
	require.Equal(t, "rotated-access", got.Config.AccessKeyID)
	require.Equal(t, "rotated-secret", got.Config.SecretAccessKey)
	require.Equal(t, "old-secret", stored.Config.SecretAccessKey)

	t.Setenv("S3_BUCKET_NAME", "different-bucket")
	got, err = resolver.ResolveBackend(context.Background(), owner, "", "")
	require.NoError(t, err)
	require.Equal(t, "original-bucket", got.Config.BucketName)
	require.Equal(t, "old-secret", got.Config.SecretAccessKey)
}
