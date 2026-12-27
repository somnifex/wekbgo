package service

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"github.com/lib/pq"
	"github.com/somnifex/wekbgo/internal/application/service/retriever"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
)

// 发布事务只切换待清理的分块集合。清理始终重读数据库，避免提交结果未知时误删当前索引。
type versionMaintenance struct {
	ID, KnowledgeBaseID, KnowledgeID, SourceID string
	KBType                                     string `gorm:"column:kb_type"`
	VectorStoreID                              *string
	Dimension, VersionNumber                   int
	ChunkIDs                                   pq.StringArray `gorm:"type:text[]"`
	Enrich                                     bool
}

func (s *knowledgeService) finishVersionMaintenance(ctx context.Context, id string) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	db := s.db.WithContext(ctx)
	var job versionMaintenance
	if err := db.Table("knowledge_version_maintenance").Where("id=?", id).Take(&job).Error; err != nil {
		logger.Warnf(ctx, "read version maintenance: %v", err)
		return
	}
	if err := s.cleanVersion(ctx, db, job); err != nil {
		logger.Warnf(ctx, "version maintenance %s: %v", id, err)
		return
	}
	if err := db.Exec("DELETE FROM knowledge_version_maintenance WHERE id=? AND (version_number=? OR version_number=0)", id, job.VersionNumber).Error; err != nil {
		logger.Warnf(ctx, "finish version maintenance: %v", err)
	}
}

func (s *knowledgeService) cleanVersion(ctx context.Context, db *gorm.DB, j versionMaintenance) error {
	// 后处理与过期索引分开重试。索引服务离线时仍可刷新 Wiki 与图谱。
	if j.VersionNumber > 0 {
		if err := s.refreshVersionReferences(ctx, db, j); err != nil {
			return err
		}
		if j.Dimension > 0 && len(j.ChunkIDs) > 0 {
			if err := requireChanged(db.Exec("UPDATE knowledge_version_maintenance SET version_number=0 WHERE id=? AND version_number=?", j.ID, j.VersionNumber)); err != nil {
				return err
			}
		}
	}
	if j.Dimension <= 0 || len(j.ChunkIDs) == 0 {
		return nil
	}
	engine, err := retriever.CreateRetrieveEngineForKB(ctx, s.retrieveEngine, s.ownership, j.VectorStoreID)
	if err != nil {
		return err
	}
	return engine.DeleteByChunkIDList(ctx, j.ChunkIDs, j.Dimension, j.KBType)
}

func (s *knowledgeService) refreshVersionReferences(ctx context.Context, db *gorm.DB, j versionMaintenance) error {
	var k types.Knowledge
	err := db.Where("id=? AND knowledge_base_id=?", j.KnowledgeID, j.KnowledgeBaseID).Take(&k).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	n, err := activeVersion(db, &k)
	if err != nil || n != j.VersionNumber {
		return err
	}
	kb, err := s.kbService.GetKnowledgeBaseByID(ctx, k.KnowledgeBaseID)
	if err != nil {
		return err
	}
	if s.wikiRepo != nil && kb.IsWikiEnabled() && j.SourceID != "" {
		source := &types.Knowledge{ID: j.SourceID, KnowledgeBaseID: kb.ID}
		refs := make(map[string]bool, len(j.ChunkIDs))
		for _, id := range j.ChunkIDs {
			refs[id] = true
		}
		if err := s.cleanupWikiReferences(ctx, source, refs); err != nil {
			return err
		}
	}
	if k.ParseStatus != types.ParseStatusCompleted {
		return nil
	}
	s.prepareWikiForReparse(ctx, &k)
	if s.graphEngine != nil {
		spaces := []types.NameSpace{{KnowledgeBase: kb.ID, Knowledge: k.ID}}
		if j.SourceID != "" {
			spaces = append(spaces, types.NameSpace{KnowledgeBase: kb.ID, Knowledge: j.SourceID})
		}
		if err := s.graphEngine.DelGraph(ctx, spaces); err != nil {
			return err
		}
	}
	if s.task == nil || !(kb.IsWikiAutoGenerateEnabled() || kb.IsGraphEnabled() || j.Enrich) {
		return nil
	}
	if err := requireChanged(db.Model(&k).Where("parse_status='completed' AND file_path=? AND knowledge_base_id=? AND (SELECT max(version_number) FROM knowledge_versions WHERE knowledge_id=?)=?", k.FilePath, kb.ID, k.ID, j.VersionNumber).Update("parse_status", types.ParseStatusProcessing)); err != nil {
		return err
	}
	if err := s.enqueueDocumentPostProcess(ctx, &k, !j.Enrich); err != nil {
		db.WithContext(context.WithoutCancel(ctx)).Model(&k).Where("parse_status='processing' AND file_path=?", k.FilePath).Update("parse_status", types.ParseStatusCompleted)
		return err
	}
	return nil
}

func (s *knowledgeService) recoverVersionMaintenance(ctx context.Context) {
	var ids []string
	err := s.db.WithContext(ctx).Raw(`WITH due AS (SELECT id FROM knowledge_version_maintenance WHERE next_run_at<=now() ORDER BY next_run_at LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE knowledge_version_maintenance m SET next_run_at=now()+interval '2 minutes' FROM due WHERE m.id=due.id RETURNING m.id`).Scan(&ids).Error
	if err != nil {
		logger.Warnf(ctx, "lease version maintenance: %v", err)
		return
	}
	for _, id := range ids {
		s.finishVersionMaintenance(ctx, id)
	}
}

// 旧的 file_hash 可能已随人工修订改变，只从原始文件补齐指纹。
func (s *knowledgeService) backfillOriginalHashes(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	db := s.db.WithContext(ctx)
	var files []types.Knowledge
	err := db.Raw(`WITH due AS (SELECT f.knowledge_id FROM knowledge_document_features f JOIN knowledges k ON k.id=f.knowledge_id
 WHERE k.source_file_hash IS NULL AND k.deleted_at IS NULL AND f.hash_retry_at<=now() AND k.file_path<>'' ORDER BY f.hash_retry_at,f.knowledge_id LIMIT 8 FOR UPDATE OF f SKIP LOCKED),
 leased AS (UPDATE knowledge_document_features f SET hash_retry_at=now()+interval '1 hour' FROM due WHERE f.knowledge_id=due.knowledge_id RETURNING f.knowledge_id)
 SELECT k.* FROM knowledges k JOIN leased l ON k.id=l.knowledge_id`).Scan(&files).Error
	if err != nil {
		logger.Warnf(ctx, "lease original fingerprints: %v", err)
		return
	}
	for _, file := range files {
		kb, err := s.kbService.GetKnowledgeBaseByID(ctx, file.KnowledgeBaseID)
		if err != nil {
			continue
		}
		fs, err := s.resolveFileServiceForPath(ctx, kb, file.FilePath)
		if err != nil {
			continue
		}
		r, err := fs.GetFile(ctx, file.FilePath)
		if err != nil {
			continue
		}
		h := md5.New()
		n, err := io.Copy(h, r)
		r.Close()
		if err != nil || n != file.FileSize {
			continue
		}
		if err = db.Model(&file).Where("source_file_hash IS NULL AND file_path=? AND knowledge_base_id=?", file.FilePath, kb.ID).UpdateColumn("source_file_hash", hex.EncodeToString(h.Sum(nil))).Error; err != nil {
			logger.Warnf(ctx, "save original fingerprint: %v", err)
		}
	}
}

func (s *knowledgeService) MaintainDocumentVersions(ctx context.Context) {
	s.recoverDocumentTasks(ctx)
	s.recoverVersionMaintenance(ctx)
	s.backfillOriginalHashes(ctx)
}
