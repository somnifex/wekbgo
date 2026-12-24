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
	require.NoError(t, db.AutoMigrate(&types.Knowledge{}))
	require.NoError(t, db.Create(&types.Knowledge{ID: "k1", KnowledgeBaseID: "kb", StorageSize: 30}).Error)
	require.NoError(t, db.Create(&types.Knowledge{ID: "other", KnowledgeBaseID: "other-kb", StorageSize: 20}).Error)
	require.NoError(t, db.Create(&types.Knowledge{ID: "foreign", KnowledgeBaseID: "kb-2", StorageSize: 40}).Error)

	repo := &knowledgeRepository{db: db}
	require.NoError(t, repo.DeleteKnowledgeListWithStorageAccounting(context.Background(), "kb", []string{"k1", "other", "foreign"}))
	require.NoError(t, repo.DeleteKnowledgeListWithStorageAccounting(context.Background(), "kb", []string{"k1"}))

	var remaining types.Knowledge
	require.NoError(t, db.First(&remaining, "id = ?", "other").Error)
	require.Equal(t, int64(20), remaining.StorageSize)
	require.NoError(t, db.First(&types.Knowledge{}, "id = ?", "foreign").Error)
	require.Error(t, db.First(&types.Knowledge{}, "id = ?", "k1").Error)
}

func TestDeleteKnowledgeListWithStorageAccountingRollsBackWhenDeleteFails(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()
	require.NoError(t, db.AutoMigrate(&types.Knowledge{}))
	require.NoError(t, db.Create(&types.Knowledge{ID: "k1", KnowledgeBaseID: "kb", StorageSize: 30}).Error)

	require.NoError(t, db.Exec("CREATE TRIGGER reject_update BEFORE UPDATE ON knowledges BEGIN SELECT RAISE(ABORT,'rejected'); END").Error)
	err = (&knowledgeRepository{db: db}).DeleteKnowledgeListWithStorageAccounting(context.Background(), "kb", []string{"k1"})
	require.ErrorContains(t, err, "rejected")
	require.NoError(t, db.First(&types.Knowledge{}, "id = ?", "k1").Error)
}
