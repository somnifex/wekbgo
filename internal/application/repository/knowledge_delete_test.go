package repository

import (
	"context"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestDeleteKnowledgeListWithStorageAccountingIsRetrySafe(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()
	require.NoError(t, db.AutoMigrate(&types.Knowledge{}, &types.Tenant{}))
	require.NoError(t, db.Create(&types.Tenant{ID: 7, StorageUsed: 100}).Error)
	require.NoError(t, db.Create(&types.Knowledge{ID: "k1", TenantID: 7, KnowledgeBaseID: "kb", StorageSize: 30}).Error)
	require.NoError(t, db.Create(&types.Knowledge{ID: "other", TenantID: 7, KnowledgeBaseID: "other-kb", StorageSize: 20}).Error)
	require.NoError(t, db.Create(&types.Tenant{ID: 99, StorageUsed: 40}).Error)
	require.NoError(t, db.Create(&types.Knowledge{ID: "foreign", TenantID: 99, KnowledgeBaseID: "kb", StorageSize: 40}).Error)

	repo := &knowledgeRepository{db: db}
	require.NoError(t, repo.DeleteKnowledgeListWithStorageAccounting(context.Background(), 7, "kb", []string{"k1", "other", "foreign"}))
	require.NoError(t, repo.DeleteKnowledgeListWithStorageAccounting(context.Background(), 7, "kb", []string{"k1"}))

	var tenant types.Tenant
	require.NoError(t, db.First(&tenant, 7).Error)
	require.Equal(t, int64(70), tenant.StorageUsed)
	var remaining types.Knowledge
	require.NoError(t, db.First(&remaining, "id = ?", "other").Error)
	require.Equal(t, int64(20), remaining.StorageSize)
	require.NoError(t, db.First(&types.Knowledge{}, "id = ?", "foreign").Error)
	var foreignTenant types.Tenant
	require.NoError(t, db.First(&foreignTenant, 99).Error)
	require.Equal(t, int64(40), foreignTenant.StorageUsed)
	require.Error(t, db.First(&types.Knowledge{}, "id = ?", "k1").Error)
}

func TestDeleteKnowledgeListWithStorageAccountingRollsBackWhenTenantUpdateFails(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()
	require.NoError(t, db.AutoMigrate(&types.Knowledge{}, &types.Tenant{}))
	require.NoError(t, db.Create(&types.Knowledge{ID: "k1", TenantID: 7, KnowledgeBaseID: "kb", StorageSize: 30}).Error)

	err = (&knowledgeRepository{db: db}).DeleteKnowledgeListWithStorageAccounting(context.Background(), 7, "kb", []string{"k1"})
	require.ErrorContains(t, err, "待扣减用量的租户不存在")
	require.NoError(t, db.First(&types.Knowledge{}, "id = ?", "k1").Error)
}
