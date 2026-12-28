package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func checkFAQCommit(t *testing.T, database *gorm.DB) {
	for _, scenario := range []string{"retry", "exhausted", "replace", "revoked", "recreated", "mixed"} {
		t.Run("FAQ/"+scenario, func(t *testing.T) {
			db := database.Begin()
			defer db.Rollback()
			store := uuid.NewString()
			kb := &types.KnowledgeBase{ID: uuid.NewString(), Name: "batch", Type: types.KnowledgeBaseTypeFAQ, VectorStoreID: &store}
			kb.EnsureDefaults()
			require.NoError(t, db.Create(kb).Error)
			doc := &types.Knowledge{ID: uuid.NewString(), KnowledgeBaseID: kb.ID, Title: "FAQ", Type: types.KnowledgeTypeFAQ, ParseStatus: "completed"}
			require.NoError(t, db.Create(doc).Error)
			require.NoError(t, db.First(doc).Error)
			ctx, err := access.WithKBTaskWrite(t.Context(), kb)
			require.NoError(t, err)
			engine := &versionTestEngine{}
			s := knowledgeService{db: db, kbService: updateKBStub{kb: kb}, repo: repository.NewKnowledgeRepository(db), chunkRepo: repository.NewChunkRepository(db), retrieveEngine: &versionTestRegistry{engine: engine}, ownership: kbDeleteStoreOwnership{}}
			row := &types.Chunk{ID: uuid.NewString(), KnowledgeID: doc.ID, KnowledgeBaseID: kb.ID, ChunkType: types.ChunkTypeFAQ, Content: "开放时间"}
			require.NoError(t, row.SetFAQMetadata(&types.FAQChunkMetadata{StandardQuestion: row.Content, Answers: []string{"九点"}}))
			if scenario == "mixed" {
				normal := &types.Chunk{ID: uuid.NewString(), KnowledgeID: doc.ID, KnowledgeBaseID: kb.ID, ChunkType: types.ChunkTypeText, Content: "正文"}
				duplicate := *row
				require.Error(t, s.chunkRepo.CreateChunks(ctx, []*types.Chunk{row, normal, &duplicate}))
				var count int64
				require.NoError(t, db.Model(&types.Chunk{}).Where("knowledge_id=?", doc.ID).Count(&count).Error)
				require.Zero(t, count)
				require.NoError(t, s.chunkRepo.CreateChunks(ctx, []*types.Chunk{row, normal}))
				for i, id := range []string{row.ID, normal.ID} {
					stored, err := s.chunkRepo.GetChunkByID(ctx, id)
					require.NoError(t, err)
					require.False(t, stored.IsEnabled)
					require.Equal(t, types.ChunkFlags(i), stored.Flags)
				}
				return
			}
			taskID := ""
			if scenario == "replace" {
				taskID = uuid.NewString()
			}
			if scenario == "recreated" {
				engine.afterIndex = func() error {
					if err := db.Delete(&types.Knowledge{}, "id=?", doc.ID).Error; err != nil {
						return err
					}
					fresh := &types.Knowledge{ID: uuid.NewString(), KnowledgeBaseID: kb.ID, Title: doc.Title, Type: doc.Type, ParseStatus: "completed"}
					return db.Create(fresh).Error
				}
			}
			attempts := 0
			recheck := func(tx *gorm.DB) error {
				if tx == db {
					return nil
				}
				attempts++
				if scenario == "revoked" {
					return access.ErrForbidden
				}
				// Simulate a concurrent change just before the transaction commits.
				if scenario == "exhausted" || scenario == "replace" {
					return errFAQSnapshotChanged
				}
				return nil
			}
			if scenario == "retry" {
				// The first comparison sees a changed storage snapshot before recheck.
				engine.afterIndex = func() error {
					return db.Model(&types.Knowledge{}).Where("id=?", doc.ID).Updates(map[string]any{"updated_at": doc.UpdatedAt.Add(time.Second), "storage_size": 42}).Error
				}
			}
			err = s.commitFAQBatch(ctx, kb, doc, kbDeleteEmbedder{}, []*types.Chunk{row}, nil, taskID, recheck)
			require.Equal(t, 1, engine.batchCalls)
			require.Equal(t, []string{row.ID}, engine.written)
			var count int64
			require.NoError(t, db.Model(&types.Chunk{}).Where("knowledge_base_id=?", kb.ID).Count(&count).Error)
			if scenario == "retry" {
				require.NoError(t, err)
				require.Equal(t, 1, attempts)
				require.EqualValues(t, 58, doc.StorageSize)
				require.EqualValues(t, 1, count)
				require.Empty(t, engine.deleted)
				return
			}
			require.Zero(t, count)
			require.Equal(t, engine.written, engine.deleted)
			switch scenario {
			case "recreated":
				require.ErrorIs(t, err, asynq.SkipRetry)
				require.Zero(t, attempts)
			case "revoked":
				require.ErrorIs(t, err, access.ErrForbidden)
				require.Equal(t, 1, attempts)
			case "replace":
				require.ErrorIs(t, err, errFAQSnapshotChanged)
				require.Equal(t, 1, attempts)
			case "exhausted":
				require.ErrorIs(t, err, errFAQSnapshotChanged)
				require.Equal(t, 3, attempts)
			}
		})
	}
}
