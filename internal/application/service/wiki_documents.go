package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/somnifex/wekbgo/internal/application/service/retriever"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrWikiRetryUnavailable = errors.New("wiki retry unavailable")

// Legacy failures have no source revision. Only start over if no newer
// processing, chunk changes or durable result can supersede the failed work.
func (s *DocumentProgressService) legacyWikiFailureSQL() string {
	return `SELECT d.id FROM task_dead_letters d WHERE ` + s.currentWikiFailureSQL() + `
	 AND ` + s.jsonText("d.payload", "knowledge_id") + `=k.id AND ` + s.jsonText("d.payload", "op") + `='ingest'
	 AND NOT EXISTS (SELECT 1 FROM chunks c WHERE c.knowledge_id=k.id AND c.knowledge_base_id=k.knowledge_base_id
	   AND (c.updated_at>d.failed_at OR c.deleted_at>d.failed_at))
	 AND NOT EXISTS (SELECT 1 FROM knowledge_processing_spans sp WHERE sp.knowledge_id=k.id
	   AND sp.name='postprocess.wiki' AND sp.status IN ('done','skipped') AND COALESCE(sp.finished_at,sp.updated_at)>d.failed_at)
	 ORDER BY d.failed_at DESC,d.id DESC LIMIT 1`
}

// Resolve active jobs before historical results. Filter before pagination and
// never expose the stored plan or the model input in a list response.
func (s *DocumentProgressService) WikiDocuments(ctx context.Context, kb, status string, page, size int) (*types.WikiDocuments, error) {
	var out *types.WikiDocuments
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		reader := *s
		reader.db = tx
		var err error
		out, err = reader.wikiDocumentsInSnapshot(ctx, kb, status, page, size)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	return out, nil
}

const wikiDocumentsBatchSize = 300

type wikiDocumentCandidate struct {
	ID              string
	KnowledgeBaseID string
	FileHash        string
	FilePath        string
	HasArchive      bool
}

func (s *DocumentProgressService) wikiDocumentsInSnapshot(ctx context.Context, kb, status string, page, size int) (*types.WikiDocuments, error) {
	out := &types.WikiDocuments{Documents: []types.WikiDocument{}}
	var candidates []wikiDocumentCandidate
	if err := s.query(ctx, DocumentProgressFilter{KnowledgeBaseID: kb, Status: "all"}).
		Where("NOT k.version_stage").
		Select(`k.id,k.knowledge_base_id,k.file_hash,k.file_path,EXISTS (SELECT 1 FROM wiki_ingest_results wr
 WHERE wr.knowledge_id=k.id AND wr.knowledge_base_id=k.knowledge_base_id AND wr.source_attempt=` + documentAttemptSQL + ` AND wr.source_revision<>'') AS has_archive`).
		Find(&candidates).Error; err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return out, nil
	}

	archivedCandidates := make([]wikiDocumentCandidate, 0)
	for _, candidate := range candidates {
		if candidate.HasArchive {
			archivedCandidates = append(archivedCandidates, candidate)
		}
	}
	revisions, err := s.wikiDocumentRevisions(ctx, archivedCandidates)
	if err != nil {
		return nil, err
	}
	rows := make([]types.WikiDocument, 0, len(candidates))
	for start := 0; start < len(candidates); start += wikiDocumentsBatchSize {
		end := min(start+wikiDocumentsBatchSize, len(candidates))
		ids := make([]string, 0, end-start)
		valid := make([][]any, 0, end-start)
		for _, candidate := range candidates[start:end] {
			ids = append(ids, candidate.ID)
			if rev := revisions[candidate.ID]; rev != "" {
				valid = append(valid, []any{candidate.ID, rev})
			}
		}
		batch, err := s.wikiDocumentRows(ctx, kb, ids, valid)
		if err != nil {
			return nil, err
		}
		rows = append(rows, batch...)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].KnowledgeID < rows[j].KnowledgeID })
	for _, row := range rows {
		if row.WikiStatus == "partial" || row.WikiStatus == "failed" {
			out.FailedTotal++
		}
		if status == "" || row.WikiStatus == status {
			out.Documents = append(out.Documents, row)
		}
	}
	out.Total = int64(len(out.Documents))
	start := (page - 1) * size
	if start < 0 {
		start = 0
	}
	if start >= len(out.Documents) {
		out.Documents = []types.WikiDocument{}
		return out, nil
	}
	end := len(out.Documents)
	if size >= 0 && start+size < end {
		end = start + size
	}
	out.Documents = out.Documents[start:end]
	return out, nil
}

func (s *DocumentProgressService) wikiDocumentRevisions(ctx context.Context, candidates []wikiDocumentCandidate) (map[string]string, error) {
	revisions := make(map[string]string, len(candidates))
	if len(candidates) == 0 {
		return revisions, nil
	}
	if s.db.Dialector.Name() != "sqlite" {
		for start := 0; start < len(candidates); start += wikiDocumentsBatchSize {
			end := min(start+wikiDocumentsBatchSize, len(candidates))
			ids := make([]string, 0, end-start)
			for _, candidate := range candidates[start:end] {
				ids = append(ids, candidate.ID)
			}
			var rows []struct {
				KnowledgeID string
				Revision    string
			}
			err := s.db.WithContext(ctx).Table("knowledges k").
				Select(`k.id AS knowledge_id, md5(COALESCE(k.file_hash,'') || '/' || COALESCE(k.file_path,'') || COALESCE(string_agg(c.id || ':' || c.content_revision || ':' || c.is_enabled || ':' || extract(epoch FROM c.updated_at)::text, ',' ORDER BY c.id),'')) AS revision`).
				Joins("LEFT JOIN chunks c ON c.knowledge_id=k.id AND c.knowledge_base_id=k.knowledge_base_id AND c.deleted_at IS NULL").
				Where("k.id IN ?", ids).Group("k.id,k.file_hash,k.file_path").Scan(&rows).Error
			if err != nil {
				return nil, err
			}
			for _, row := range rows {
				revisions[row.KnowledgeID] = row.Revision
			}
		}
		return revisions, nil
	}

	type revisionChunk struct {
		KnowledgeID     string
		ID              string
		ContentRevision int
		IsEnabled       bool
		UpdatedAt       time.Time
	}
	for start := 0; start < len(candidates); start += wikiDocumentsBatchSize {
		end := min(start+wikiDocumentsBatchSize, len(candidates))
		ids := make([]string, 0, end-start)
		for _, candidate := range candidates[start:end] {
			ids = append(ids, candidate.ID)
		}
		var chunks []revisionChunk
		if err := s.db.WithContext(ctx).Model(&types.Chunk{}).
			Select("chunks.knowledge_id,chunks.id,chunks.content_revision,chunks.is_enabled,chunks.updated_at").
			Joins("JOIN knowledges k ON k.id=chunks.knowledge_id AND k.knowledge_base_id=chunks.knowledge_base_id").
			Where("chunks.knowledge_id IN ?", ids).Order("chunks.knowledge_id,chunks.id").Find(&chunks).Error; err != nil {
			return nil, err
		}
		grouped := make(map[string][]revisionChunk)
		for _, chunk := range chunks {
			grouped[chunk.KnowledgeID] = append(grouped[chunk.KnowledgeID], chunk)
		}
		// Keep this encoding identical to documentRevision's SQLite branch.
		for _, candidate := range candidates[start:end] {
			h := sha256.New()
			fmt.Fprintf(h, "%q/%q", candidate.FileHash, candidate.FilePath)
			for _, chunk := range grouped[candidate.ID] {
				fmt.Fprintf(h, "/%q:%d:%t:%s", chunk.ID, chunk.ContentRevision, chunk.IsEnabled, chunk.UpdatedAt.UTC().Format(time.RFC3339Nano))
			}
			revisions[candidate.ID] = fmt.Sprintf("%x", h.Sum(nil))
		}
	}
	return revisions, nil
}

type manualWikiState struct {
	KnowledgeID, WikiStatus, Reason     string
	Active, Dirty, Ready                bool
	Completed                           int64
	PagesTotal, PagesDone               int
	ModelCalls, ReportedCalls, Attempts int
	Tokens                              int64
}

func (s *DocumentProgressService) manualWikiProgress(ctx context.Context, ids []string) ([]manualWikiState, error) {
	var result []manualWikiState
	draftKind := s.jsonText("d.data", "Type")
	if s.db.Name() != "sqlite" {
		draftKind = s.jsonText("CAST(d.data AS jsonb)", "Type")
	}
	err := s.db.WithContext(ctx).Raw(`SELECT k.id AS knowledge_id,
 CASE WHEN i.state='succeeded' AND (c.seq IS NULL OR c.seq<=r.snapshot) THEN 'completed'
 WHEN r.state IN ('pending','running','canceling') AND i.state IN ('pending','mapped') THEN CASE WHEN r.state='pending' THEN 'pending' ELSE 'running' END
 WHEN i.state IN ('failed','blocked','conflict') AND (c.seq IS NULL OR c.seq<=r.snapshot) THEN 'failed'
 ELSE 'not_started' END AS wiki_status,
 i.reason,r.completed, u.model_calls,u.reported_calls,u.tokens,CASE WHEN i.id IS NULL THEN 0 ELSE 1 END AS attempts, c.seq IS NOT NULL AS dirty,
 k.enable_status='enabled' AND k.parse_status='completed' AS ready,
 EXISTS(SELECT 1 FROM association_runs a WHERE a.kb=k.knowledge_base_id AND a.state IN ('pending','running','canceling')) AS active,
 (SELECT count(*) FROM association_wiki_drafts d WHERE d.run_id=r.id AND d.doc=k.id AND `+draftKind+`<>'retract') AS pages_total,
 (SELECT count(*) FROM association_wiki_drafts d JOIN association_run_items p ON p.run_id=d.run_id AND p.kind='publish' AND p.object_id=d.slug WHERE d.run_id=r.id AND d.doc=k.id AND `+draftKind+`<>'retract' AND p.state='succeeded') AS pages_done
 FROM knowledges k LEFT JOIN association_changes c ON c.kb=k.knowledge_base_id AND c.kind='wiki' AND c.object_id=k.id
 LEFT JOIN association_run_items i ON i.id=(SELECT item.id FROM association_run_items item JOIN association_runs b ON b.id=item.run_id WHERE b.kb=k.knowledge_base_id AND item.kind='wiki' AND item.object_id=k.id ORDER BY b.created DESC,b.id DESC LIMIT 1)
 LEFT JOIN association_runs r ON r.id=i.run_id LEFT JOIN association_wiki_usage u ON u.item_id=i.id WHERE k.id IN ? AND NOT k.version_stage AND k.deleted_at IS NULL`, ids).Scan(&result).Error
	return result, err
}

func (s *DocumentProgressService) wikiDocumentRows(ctx context.Context, kb string, ids []string, validArchives [][]any) ([]types.WikiDocument, error) {
	base := s.query(ctx, DocumentProgressFilter{KnowledgeBaseID: kb, Status: "all"}).Where("NOT k.version_stage").Where("k.id IN ?", ids).
		Joins("LEFT JOIN task_pending_ops job ON job.id=(SELECT MAX(p.id) FROM task_pending_ops p WHERE " + s.pendingSQL() + ")").
		Joins("LEFT JOIN wiki_ingest_plans wp ON wp.pending_op_id=job.id").
		Joins(`LEFT JOIN (SELECT pending_op_id,COUNT(*) AS total,SUM(CASE WHEN applied OR handed_off THEN 1 ELSE 0 END) AS done,SUM(CASE WHEN attempts>1 THEN attempts-1 ELSE 0 END) AS retries FROM wiki_ingest_page_progress GROUP BY pending_op_id) pg ON pg.pending_op_id=job.id`)
	archiveJoin := `LEFT JOIN wiki_ingest_results wr ON wr.knowledge_id=k.id AND wr.knowledge_base_id=k.knowledge_base_id AND wr.source_attempt=` + documentAttemptSQL
	var archiveArgs []any
	if len(validArchives) == 0 {
		archiveJoin += ` AND 1=0`
	} else {
		archiveJoin += ` AND (wr.knowledge_id,wr.source_revision) IN ?`
		archiveArgs = append(archiveArgs, validArchives)
	}
	base = base.Joins(archiveJoin, archiveArgs...).
		Joins(`LEFT JOIN task_dead_letters legacy ON job.id IS NULL AND wr.knowledge_id IS NULL
 AND NOT EXISTS (SELECT 1 FROM wiki_ingest_results archived WHERE archived.knowledge_base_id=k.knowledge_base_id
   AND archived.knowledge_id=k.id AND archived.source_attempt=`+documentAttemptSQL+`)
 AND legacy.id=(`+s.legacyWikiFailureSQL()+`)`).
		Select(`k.id AS knowledge_id,COALESCE(NULLIF(k.title,''),k.file_name,'') AS title,k.parse_status,
 CASE WHEN job.claimed_at>=? THEN 'running' WHEN job.id IS NOT NULL THEN 'pending' WHEN legacy.id IS NOT NULL THEN 'failed' ELSE COALESCE(wr.wiki_status,'not_started') END AS wiki_status,
 wr.updated_at AS wiki_updated_at,
 COALESCE(wp.attempts,wr.attempts,0) AS attempts,COALESCE(job.fail_count,wr.fail_count,legacy.fail_count,0) AS fail_count,
 COALESCE(wp.model_calls,wr.model_calls,0) AS model_calls,COALESCE(wp.reported_calls,wr.reported_calls,0) AS reported_calls,COALESCE(wp.tokens,wr.tokens,0) AS tokens,
 COALESCE(pg.total,wr.pages_total,0) AS pages_total,COALESCE(pg.done,wr.pages_done,0) AS pages_done,COALESCE(pg.retries,wr.page_retries,0) AS page_retries,
 CASE WHEN job.id IS NULL THEN COALESCE(wr.last_error,'') ELSE '' END AS last_error,
 CASE WHEN `+s.wikiEnabledSQL()+` AND k.parse_status='completed' AND k.enable_status='enabled' AND (
   legacy.id IS NOT NULL OR (job.id IS NULL AND wr.snapshot<>'' AND wr.wiki_status IN ('partial','failed')) OR
   (job.claimed_at IS NULL AND job.enqueued_at<? AND wp.format_version=1 AND CAST(`+s.jsonText("job.payload", "manual_retry")+` AS TEXT) IN ('true','1'))
 ) THEN TRUE ELSE FALSE END AS can_retry`, time.Now().UTC().Add(-WikiClaimStaleAfter()), time.Now().UTC().Add(-wikiIngestDelay))
	var rows []types.WikiDocument
	if err := base.Scan(&rows).Error; err != nil {
		return nil, err
	}
	if s.builds != nil {
		progress, err := s.manualWikiProgress(ctx, ids)
		if err != nil {
			return nil, err
		}
		byID := map[string]manualWikiState{}
		for _, p := range progress {
			byID[p.KnowledgeID] = p
		}
		canRetry := access.AllowAssociation(ctx, kb, policy.TaskRetry) && access.AssociationAllowed(ctx, types.AssociationRun{KB: kb, Targets: "wiki", Mode: "incremental"}, true)
		for i := range rows {
			d := &rows[i]
			p := byID[d.KnowledgeID]
			d.CanRetry = canRetry && p.Ready && !p.Active && p.WikiStatus == "failed"
			if p.WikiStatus == "not_started" && !p.Dirty {
				continue
			}
			d.WikiIngestResult = types.WikiIngestResult{KnowledgeID: d.KnowledgeID, WikiStatus: p.WikiStatus, PagesDone: p.PagesDone, PagesTotal: p.PagesTotal, Attempts: p.Attempts, ModelCalls: p.ModelCalls, ReportedCalls: p.ReportedCalls, Tokens: p.Tokens}
			d.WikiUpdatedAt = nil
			if p.Completed > 0 {
				at := time.UnixMilli(p.Completed)
				d.WikiUpdatedAt = &at
			}
		}
	}
	return rows, nil
}

func (s *DocumentProgressService) RetryWikiDocuments(ctx context.Context, kb string, ids []string, registry interfaces.RetrieveEngineRegistry, stores retriever.StoreAvailability) (int, error) {
	unique := map[string]bool{}
	var ordered []string
	for _, id := range ids {
		if id == "" || !validWikiStartKnowledgeID(id) {
			return 0, ErrWikiRetryUnavailable
		}
		if !unique[id] {
			ordered = append(ordered, id)
			unique[id] = true
		}
	}
	if len(ordered) == 0 || len(ordered) > 100 || kb == "" || s.task == nil {
		return 0, ErrWikiRetryUnavailable
	}
	sort.Strings(ordered)
	var binding types.KnowledgeBase
	if err := s.db.WithContext(ctx).Where("id=?", kb).Take(&binding).Error; err != nil {
		return 0, err
	}
	if binding.HasVectorStore() {
		if err := retriever.VerifyBinding(ctx, registry, stores, *binding.VectorStoreID); err != nil {
			return 0, err
		}
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current types.KnowledgeBase
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=?", kb).Take(&current).Error; err != nil {
			return err
		}
		if !current.IsWikiEnabled() || !current.IsWikiAutoGenerateEnabled() || !current.SharesStoreWith(&binding) || current.EmbeddingModelID != binding.EmbeddingModelID {
			return ErrWikiRetryUnavailable
		}
		for _, id := range ordered {
			if err := restoreWikiDocument(tx, kb, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(ordered), enqueueWikiIngestTrigger(ctx, s.task, kb)
}

func restoreWikiDocument(tx *gorm.DB, kb, id string) error {
	attempt, rev, err := wikiSourceIdentity(tx, kb, id)
	if err != nil {
		return err
	}
	var count int64
	if err := tx.Model(&types.Knowledge{}).Where("knowledge_base_id=? AND id=? AND parse_status=? AND enable_status='enabled' AND NOT version_stage", kb, id, types.ParseStatusCompleted).Count(&count).Error; err != nil {
		return err
	}
	if count != 1 {
		return ErrWikiRetryUnavailable
	}
	trim := "BTRIM(content, ?)"
	if tx.Dialector.Name() == "sqlite" {
		trim = "TRIM(content, ?)"
	}
	if err := tx.Model(&types.Chunk{}).Where("knowledge_id=? AND knowledge_base_id=? AND is_enabled AND index_status='ready' AND chunk_type IN ?", id, kb, []string{"text", "image_ocr", ""}).
		Where(trim+" <> ''", " \t\r\n\v\f\u00a0\u3000").Limit(1).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("%w: no non-empty ready body chunks", ErrWikiRetryUnavailable)
	}
	var unfinished int64
	if err := tx.Model(&types.Chunk{}).Where("knowledge_id=? AND knowledge_base_id=? AND index_status <> 'ready'", id, kb).Count(&unfinished).Error; err != nil {
		return err
	}
	if unfinished > 0 {
		return fmt.Errorf("%w: source chunks are not fully indexed", ErrWikiRetryUnavailable)
	}
	var pending []types.TaskPendingOp
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("task_type=? AND scope=? AND scope_id=? AND dedup_key=?", wikiTaskType, wikiTaskScope, kb, id).
		Limit(2).Find(&pending).Error; err != nil {
		return err
	}
	if len(pending) > 0 {
		// A previous retry may have committed before delivery of its wake-up failed.
		row := pending[0]
		var op WikiPendingOp
		if len(pending) != 1 || row.ClaimedAt != nil || row.Op != WikiOpIngest ||
			json.Unmarshal(row.Payload, &op) != nil || !op.ManualRetry || op.Op != WikiOpIngest || op.KnowledgeID != id || op.Attempt != attempt {
			return ErrWikiRetryUnavailable
		}
		if err := tx.Model(&types.WikiIngestPlan{}).
			Where("pending_op_id=? AND knowledge_base_id=? AND knowledge_id=? AND format_version=1 AND source_attempt=? AND source_revision=?", row.ID, kb, id, attempt, rev).
			Count(&count).Error; err != nil {
			return err
		}
		if count != 1 {
			return ErrWikiRetryUnavailable
		}
		return nil
	}
	snap, err := wikiRetrySnapshot(tx, kb, id, attempt, rev)
	if err != nil {
		return err
	}
	p := &snap.Plan
	if p.FormatVersion != 1 || p.KnowledgeBaseID != kb || p.KnowledgeID != id || p.SourceAttempt != attempt || p.SourceRevision == "" || p.SourceRevision != rev {
		return ErrWikiRetryUnavailable
	}
	raw, err := json.Marshal(WikiPendingOp{KnowledgeID: id, Op: WikiOpIngest, Attempt: attempt, Language: p.Language, ManualRetry: true})
	if err != nil {
		return err
	}
	row := types.TaskPendingOp{ScopeID: kb, TaskType: wikiTaskType, Scope: wikiTaskScope, DedupKey: id, Op: WikiOpIngest, Payload: raw, EnqueuedAt: time.Now().UTC()}
	if err := tx.Create(&row).Error; err != nil {
		return err
	}
	p.PendingOpID = row.ID
	p.Attempts = 0
	p.LockWaits = 0
	if err := tx.Create(p).Error; err != nil {
		return err
	}
	for i := range snap.Pages {
		v := &snap.Pages[i]
		v.PendingOpID = row.ID
		if !v.Applied {
			v.Attempts = 0
			v.Correction = false
		}
	}
	if len(snap.Pages) > 0 {
		if err := tx.CreateInBatches(snap.Pages, 75).Error; err != nil {
			return err
		}
	}
	for i := range snap.Steps {
		snap.Steps[i].PendingOpID = row.ID
	}
	if len(snap.Steps) > 0 {
		return tx.CreateInBatches(snap.Steps, 100).Error
	}
	return nil
}

func wikiRetrySnapshot(tx *gorm.DB, kb, id string, attempt int, rev string) (types.WikiRecoverySnapshot, error) {
	var snap types.WikiRecoverySnapshot
	var result types.WikiIngestResult
	res := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("knowledge_base_id=? AND knowledge_id=? AND source_attempt=? AND source_revision=?", kb, id, attempt, rev).
		Limit(1).Find(&result)
	if res.Error != nil {
		return snap, res.Error
	}
	if res.RowsAffected != 0 {
		if (result.WikiStatus != "failed" && result.WikiStatus != "partial") || json.Unmarshal([]byte(result.Snapshot), &snap) != nil {
			return snap, ErrWikiRetryUnavailable
		}
		return snap, nil
	}
	var legacy types.TaskDeadLetter
	query := NewDocumentProgressService(tx, nil).legacyWikiFailureSQL()
	res = tx.Table("knowledges k").Select("legacy.payload").Joins("JOIN task_dead_letters legacy ON legacy.id=("+query+")").
		Where("NOT EXISTS (SELECT 1 FROM wiki_ingest_results WHERE knowledge_base_id=? AND knowledge_id=? AND source_attempt=?)", kb, id, attempt).
		Where("k.id=? AND k.knowledge_base_id=?", id, kb).Limit(1).Scan(&legacy)
	if res.Error != nil {
		return snap, res.Error
	}
	var op WikiPendingOp
	if res.RowsAffected == 0 || json.Unmarshal(legacy.Payload, &op) != nil || op.KnowledgeID != id || op.Op != WikiOpIngest || (op.Attempt != 0 && op.Attempt != attempt) {
		return snap, ErrWikiRetryUnavailable
	}
	snap.Plan = types.WikiIngestPlan{KnowledgeBaseID: kb, KnowledgeID: id, SourceAttempt: attempt, SourceRevision: rev,
		FormatVersion: 1, Language: op.Language, UpdatedAt: time.Now().UTC()}
	return snap, nil
}
