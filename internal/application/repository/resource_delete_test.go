package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func resourceCleanupRepository(t *testing.T) (*resourceRepository, *types.StoredResource) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	require.NoError(t, db.AutoMigrate(&types.StoredResource{}, &types.ResourceBinding{}))
	resource := &types.StoredResource{ID: "resource-1", TenantID: 7, Handle: "abcdefghijklmnopqrstuv", StorageBackendID: "storage-1", Provider: "local", PhysicalPath: "local://7/kb/image.png", LocationHash: "location-1"}
	require.NoError(t, db.Create(resource).Error)
	repo := &resourceRepository{db: db}
	require.NoError(t, repo.CreateBinding(context.Background(), &types.ResourceBinding{TenantID: 7, ResourceID: resource.ID, OwnerType: types.ResourceOwnerKnowledge, OwnerID: "k1", Relation: types.ResourceRelationExtractedImage}))
	return repo, resource
}

func TestResourceDeleteForOwnersKeepsSharedFile(t *testing.T) {
	repo, resource := resourceCleanupRepository(t)
	ctx := context.Background()
	require.NoError(t, repo.CreateBinding(ctx, &types.ResourceBinding{TenantID: 7, ResourceID: resource.ID, OwnerType: types.ResourceOwnerMessage, OwnerID: "message-1", Relation: types.ResourceRelationArtifact}))
	require.NoError(t, repo.DeleteForOwners(ctx, 7, resource.Handle, types.ResourceOwnerKnowledge, []string{"k1"}, func(string) error {
		t.Fatal("其他所有者仍在引用时不得删除文件")
		return nil
	}))
	count, err := repo.CountBindings(ctx, resource.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
	stored, err := repo.GetByHandle(ctx, resource.Handle)
	require.NoError(t, err)
	require.NotNil(t, stored)
}

func TestResourceDeleteForOwnersRetainsReferenceOnFileFailure(t *testing.T) {
	repo, resource := resourceCleanupRepository(t)
	ctx := context.Background()
	wantErr := errors.New("对象存储暂时不可用")
	err := repo.DeleteForOwners(ctx, 7, resource.Handle, types.ResourceOwnerKnowledge, []string{"k1"}, func(path string) error {
		require.Equal(t, resource.PhysicalPath, path)
		return wantErr
	})
	require.ErrorIs(t, err, wantErr)
	handles, err := repo.ListHandlesByOwner(ctx, types.ResourceOwnerKnowledge, []string{"k1"}, []string{types.ResourceRelationExtractedImage})
	require.NoError(t, err)
	require.Equal(t, []string{resource.Handle}, handles)
	deletes := 0
	remove := func(path string) error {
		require.Equal(t, resource.PhysicalPath, path)
		deletes++
		return nil
	}
	require.NoError(t, repo.DeleteForOwners(ctx, 7, resource.Handle, types.ResourceOwnerKnowledge, []string{"k1"}, remove))
	require.NoError(t, repo.DeleteForOwners(ctx, 7, resource.Handle, types.ResourceOwnerKnowledge, []string{"k1"}, remove))
	require.Equal(t, 1, deletes)
	count, err := repo.CountBindings(ctx, resource.ID)
	require.NoError(t, err)
	require.Zero(t, count)
	stored, err := repo.GetByHandle(ctx, resource.Handle)
	require.NoError(t, err)
	require.Nil(t, stored)
	err = repo.CreateBinding(ctx, &types.ResourceBinding{TenantID: 7, ResourceID: resource.ID, OwnerType: types.ResourceOwnerMessage, OwnerID: "late-message"})
	require.ErrorIs(t, err, types.ErrStoredResourceNotFound)
}

func TestResourceDeleteForOwnersRollsBackAfterPhysicalDelete(t *testing.T) {
	repo, resource := resourceCleanupRepository(t)
	ctx := context.Background()
	wantErr := errors.New("目录状态写入失败")
	require.NoError(t, repo.db.Callback().Update().Before("gorm:update").Register("fail-resource-state", func(tx *gorm.DB) { tx.AddError(wantErr) }))
	deletes := 0
	remove := func(string) error { deletes++; return nil }
	err := repo.DeleteForOwners(ctx, 7, resource.Handle, types.ResourceOwnerKnowledge, []string{"k1"}, remove)
	require.ErrorIs(t, err, wantErr)
	handles, err := repo.ListHandlesByOwner(ctx, types.ResourceOwnerKnowledge, []string{"k1"}, []string{types.ResourceRelationExtractedImage})
	require.NoError(t, err)
	require.Equal(t, []string{resource.Handle}, handles)
	require.NoError(t, repo.db.Callback().Update().Remove("fail-resource-state"))
	require.NoError(t, repo.DeleteForOwners(ctx, 7, resource.Handle, types.ResourceOwnerKnowledge, []string{"k1"}, remove))
	require.Equal(t, 2, deletes)
}

func TestResourceDeleteForOwnersEnforcesTenant(t *testing.T) {
	repo, resource := resourceCleanupRepository(t)
	ctx := context.Background()
	require.NoError(t, repo.DeleteForOwners(ctx, 99, resource.Handle, types.ResourceOwnerKnowledge, []string{"k1"}, func(string) error {
		t.Fatal("不得清理其他租户的物理文件")
		return nil
	}))
	count, err := repo.CountBindings(ctx, resource.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
	err = repo.CreateBinding(ctx, &types.ResourceBinding{TenantID: 99, ResourceID: resource.ID, OwnerType: types.ResourceOwnerKnowledge, OwnerID: "foreign"})
	require.ErrorIs(t, err, types.ErrStoredResourceNotFound)
}
