package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/somnifex/wekbgo/internal/application/repository"
	filesvc "github.com/somnifex/wekbgo/internal/application/service/file"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type kbDeleteFailingStorage struct {
	interfaces.FileService
	err   error
	calls int
}

func (s *kbDeleteFailingStorage) DeleteFile(ctx context.Context, path string) error {
	s.calls++
	if s.err != nil {
		return s.err
	}
	return s.FileService.DeleteFile(ctx, path)
}

func TestKBDeleteWorkerRetriesFileAndAccountingFailuresWithRegisteredImage(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()
	require.NoError(t, db.AutoMigrate(&types.Knowledge{}, &types.Tenant{}, &types.StoredResource{}, &types.ResourceBinding{}))
	require.NoError(t, db.Create(&types.Tenant{ID: 7, StorageUsed: 100}).Error)
	require.NoError(t, db.Create(&types.Knowledge{ID: "k1", TenantID: 7, KnowledgeBaseID: "kb", EmbeddingModelID: "model", StorageSize: 30}).Error)
	root := t.TempDir()
	imagePath := filepath.Join(root, "7", "exports", "image.png")
	require.NoError(t, os.MkdirAll(filepath.Dir(imagePath), 0o755))
	require.NoError(t, os.WriteFile(imagePath, []byte("extracted image"), 0o600))
	resource := &types.StoredResource{ID: "image-1", Handle: "abcdefghijklmnopqrstuv", TenantID: 7, Provider: "local", StorageBackendID: "storage-1", PhysicalPath: "local://7/exports/image.png", LocationHash: "image-location"}
	resourceRepo := repository.NewResourceRepository(db)
	require.NoError(t, resourceRepo.Create(context.Background(), resource))
	require.NoError(t, resourceRepo.CreateBinding(context.Background(), &types.ResourceBinding{ResourceID: resource.ID, TenantID: 7, OwnerType: types.ResourceOwnerKnowledge, OwnerID: "k1", Relation: types.ResourceRelationExtractedImage}))
	worker, task, _ := kbDeleteWorker(t)
	worker.kgRepo = repository.NewKnowledgeRepository(db)
	worker.tenantRepo = repository.NewTenantRepository(db)
	worker.resourceCatalog = NewResourceCatalog(resourceRepo)
	fileErr := errors.New("图片删除暂时失败")
	storage := &kbDeleteFailingStorage{FileService: filesvc.NewResourceCatalogFileService(filesvc.NewBackendScopedFileService("storage-1", filesvc.NewLocalFileService(root, "")), worker.resourceCatalog), err: fileErr}
	worker.storageResolver = &knowledgeStorageResolver{services: map[string]interfaces.FileService{"storage-1": storage}}

	assertRetained := func() {
		t.Helper()
		require.NoError(t, db.First(&types.Knowledge{}, "id = ?", "k1").Error)
		var tenant types.Tenant
		require.NoError(t, db.First(&tenant, 7).Error)
		require.Equal(t, int64(100), tenant.StorageUsed)
	}
	require.ErrorIs(t, worker.ProcessKBDelete(context.Background(), task), fileErr)
	assertRetained()
	refs, err := worker.resourceCatalog.ListReferencesByOwner(context.Background(), types.ResourceOwnerKnowledge, "k1")
	require.NoError(t, err)
	require.Equal(t, []string{types.BuildResourcePath(resource.Handle)}, refs)
	_, err = os.Stat(imagePath)
	require.NoError(t, err)

	storage.err = nil
	accountingErr := errors.New("租户用量写入失败")
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("fail-tenant-accounting", func(tx *gorm.DB) {
		if tx.Statement.Table == "tenants" {
			tx.AddError(accountingErr)
		}
	}))
	require.ErrorIs(t, worker.ProcessKBDelete(context.Background(), task), accountingErr)
	assertRetained()
	_, err = os.Stat(imagePath)
	require.True(t, os.IsNotExist(err))
	require.NoError(t, db.Callback().Update().Remove("fail-tenant-accounting"))
	require.NoError(t, worker.ProcessKBDelete(context.Background(), task))
	require.NoError(t, worker.ProcessKBDelete(context.Background(), task))
	var tenant types.Tenant
	require.NoError(t, db.First(&tenant, 7).Error)
	require.Equal(t, int64(70), tenant.StorageUsed)
	require.ErrorIs(t, db.First(&types.Knowledge{}, "id = ?", "k1").Error, gorm.ErrRecordNotFound)
	require.Equal(t, 2, storage.calls)
}
