package service

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"time"
)

const associationLease = 90

var errAssociationLost = errors.New("association lease lost")
var errAssociationConflict = errors.New("input changed")

type associationJob struct {
	ID    string
	Epoch int64
}
type associationWorker struct {
	service *knowledgeBaseService
	run     types.AssociationRun
	kb      *types.KnowledgeBase
	ctx     context.Context
}

func (s *knowledgeBaseService) DispatchAssociations(ctx context.Context) {
	db := s.db.WithContext(ctx)
	now := time.Now().Unix()
	db.Model(&types.AssociationRun{}).Where("state='canceling' AND lease<=?", now).Updates(map[string]any{"state": "canceled", "completed": time.Now().UnixMilli()})
	var runs []types.AssociationRun
	if err := db.Where("state IN ('pending','running') AND lease<=?", now).Order("created").Limit(8).Find(&runs).Error; err != nil {
		return
	}
	for _, r := range runs {
		claim := db.Model(&r).Where("state IN ('pending','running') AND epoch=? AND lease<=?", r.Epoch, now).Updates(map[string]any{"epoch": gorm.Expr("epoch+1"), "state": "pending", "lease": now + associationLease})
		if claim.RowsAffected != 1 {
			continue
		}
		job := associationJob{ID: r.ID, Epoch: r.Epoch + 1}
		body, _ := json.Marshal(job)
		if _, err := s.asynqClient.Enqueue(asynq.NewTask(types.TypeAssociationBuild, body), asynq.Queue(types.QueueWiki), asynq.Timeout(2*time.Hour), asynq.MaxRetry(0)); err != nil {
			db.Model(&r).Where("state='pending' AND epoch=?", job.Epoch).Update("lease", now+10)
		}
	}
}
func (w *associationWorker) owned(db *gorm.DB) *gorm.DB {
	return db.Model(&types.AssociationRun{}).Where("id=? AND state='running' AND epoch=? AND lease>?", w.run.ID, w.run.Epoch, time.Now().Unix())
}
func (w *associationWorker) check(tx *gorm.DB) (context.Context, error) {
	scope, body := access.AssociationScope(w.run)
	ctx, err := access.ResumeTask(w.ctx, tx, scope, body)
	if err != nil {
		return nil, err
	}
	var kb types.KnowledgeBase
	if err := tx.Where("id=?", w.run.KB).Take(&kb).Error; err != nil {
		return nil, err
	}
	if associationConfig(&kb, w.run) != w.run.Config {
		return nil, errAssociationConflict
	}
	return ctx, nil
}
func (w *associationWorker) authorize() (context.Context, error) {
	db := w.service.db.WithContext(w.ctx)
	var n int64
	if err := w.owned(db).Count(&n).Error; err != nil {
		return nil, err
	}
	if n != 1 {
		return nil, errAssociationLost
	}
	return w.check(db)
}

// Lock the run row before checking ownership and permissions. No model calls in this transaction.
func (w *associationWorker) commit(fn func(*gorm.DB) error) error {
	return w.service.db.WithContext(w.ctx).Transaction(func(tx *gorm.DB) error {
		guard := w.owned(tx).Update("lease", time.Now().Unix()+associationLease)
		if guard.Error != nil {
			return guard.Error
		}
		if guard.RowsAffected != 1 {
			return errAssociationLost
		}
		if err := tx.Exec("UPDATE association_states SET sequence_no=sequence_no WHERE kb=?", w.run.KB).Error; err != nil {
			return err
		}
		if _, err := w.check(tx); err != nil {
			return err
		}
		return fn(tx)
	})
}
func (w *associationWorker) heartbeat(cancel context.CancelFunc, done chan struct{}) {
	defer close(done)
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-tick.C:
			db := w.service.db.WithContext(w.ctx)
			if w.owned(db).Update("lease", time.Now().Unix()+associationLease).RowsAffected != 1 {
				cancel()
				return
			}
			if _, err := w.check(db); err != nil {
				w.stopOnError(err)
				cancel()
				return
			}
		}
	}
}
func (w *associationWorker) stopOnError(err error) {
	if w.ctx.Err() != nil || errors.Is(err, errAssociationLost) {
		return
	}
	state := "failed"
	if errors.Is(err, access.ErrForbidden) || errors.Is(err, gorm.ErrRecordNotFound) {
		state = "permission_revoked"
	}
	w.owned(w.service.db.WithContext(w.ctx)).Updates(map[string]any{"state": state, "completed": time.Now().UnixMilli()})
}
func (s *knowledgeBaseService) ProcessAssociationBuild(ctx context.Context, t *asynq.Task) error {
	var job associationJob
	if json.Unmarshal(t.Payload(), &job) != nil || job.ID == "" || job.Epoch <= 0 {
		return asynq.SkipRetry
	}
	db := s.db.WithContext(ctx)
	now := time.Now().Unix()
	claim := db.Model(&types.AssociationRun{}).Where("id=? AND epoch=? AND state='pending' AND lease>?", job.ID, job.Epoch, now).Updates(map[string]any{"state": "running", "lease": now + associationLease})
	if claim.RowsAffected != 1 {
		return claim.Error
	}
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	w := associationWorker{service: s, ctx: work, kb: &types.KnowledgeBase{}}
	if err := db.Where("id=? AND epoch=?", job.ID, job.Epoch).Take(&w.run).Error; err != nil {
		return err
	}
	defer func() {
		db.Model(&types.AssociationRun{}).Where("id=? AND epoch=? AND state='canceling'", job.ID, job.Epoch).Updates(map[string]any{"state": "canceled", "completed": time.Now().UnixMilli()})
	}()
	if _, err := w.authorize(); err != nil {
		w.stopOnError(err)
		return nil
	}
	if err := db.Where("id=?", w.run.KB).Take(w.kb).Error; err != nil {
		w.stopOnError(err)
		return err
	}
	done := make(chan struct{})
	go w.heartbeat(cancel, done)
	defer func() { cancel(); <-done }()
	if err := w.execute(); err != nil {
		w.stopOnError(err)
		if work.Err() != nil || errors.Is(err, errAssociationLost) {
			return nil
		}
		return err
	}
	return nil
}
func (w *associationWorker) execute() error {
	for _, kind := range []string{"wiki", "repair_structure", "repair_links", "graph", "match", "vector"} {
		for {
			var items []types.AssociationRunItem
			if err := w.service.db.WithContext(w.ctx).Where("run_id=? AND kind=? AND state='pending'", w.run.ID, kind).Order("id").Limit(32).Find(&items).Error; err != nil {
				return err
			}
			if len(items) == 0 {
				break
			}
			for _, item := range items {
				if item.Reason != "" {
					if err := w.failItem(item, "blocked", item.Reason); err != nil {
						return err
					}
					continue
				}
				var err error
				switch kind {
				case "vector":
					err = w.buildVector(item)
				case "wiki", "repair_structure", "repair_links":
					err = w.buildWiki(item)
				case "graph", "match":
					err = w.buildGraph(item)
				}
				if errors.Is(err, errAssociationConflict) {
					err = w.failItem(item, "conflict", "input_changed")
				}
				if err != nil {
					return err
				}
			}
		}
		if kind == "wiki" && w.run.Has("wiki") && (w.run.Mode == "incremental" || w.run.Mode == "full") {
			if err := w.publishWiki(); err != nil {
				return err
			}
		}
	}
	return w.commit(func(tx *gorm.DB) error {
		var r types.AssociationRun
		if err := tx.Where("id=?", w.run.ID).Take(&r).Error; err != nil {
			return err
		}
		state := "succeeded"
		if r.Failed > 0 || r.Total != r.Finished {
			state = "partial"
			if r.Finished == 0 {
				state = "failed"
			}
		}
		var scoped int64
		if err := tx.Model(&types.AssociationRunItem{}).Where("run_id=? AND kind='selection'", r.ID).Count(&scoped).Error; err != nil {
			return err
		}
		if scoped == 0 && r.ParentID == "" && state == "succeeded" {
			kinds := []string{}
			if r.Has("graph") {
				kinds = append(kinds, "graph")
			}
			if r.Has("wiki") && (r.Mode == "incremental" || r.Mode == "full") {
				kinds = append(kinds, "wiki")
			}
			if r.Has("wiki") && w.kb.EmbeddingModelID != "" && (r.Mode == "index" || r.Mode == "incremental" || r.Mode == "full") {
				kinds = append(kinds, "vector")
			}
			if err := tx.Exec("DELETE FROM association_changes WHERE kb=? AND kind IN ? AND object_id='' AND seq<=?", r.KB, kinds, r.Snapshot).Error; err != nil {
				return err
			}
		}
		completed := time.Now().UnixMilli()
		if err := tx.Exec("UPDATE association_states SET last_completed=? WHERE kb=?", completed, r.KB).Error; err != nil {
			return err
		}
		return w.owned(tx).Updates(map[string]any{"state": state, "completed": completed}).Error
	})
}
func (w *associationWorker) finishItem(tx *gorm.DB, item types.AssociationRunItem, state, reason string) error {
	res := tx.Model(&item).Where("run_id=? AND state IN ('pending','mapped')", w.run.ID).Updates(map[string]any{"state": state, "reason": reason})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return errAssociationLost
	}
	column := "failed"
	if state == "succeeded" {
		column = "finished"
		if item.Seq > 0 {
			if err := tx.Exec("DELETE FROM association_changes WHERE kb=? AND kind=? AND object_id=? AND seq=?", w.run.KB, item.Kind, item.ObjectID, item.Seq).Error; err != nil {
				return err
			}
		}
	}
	return w.owned(tx).Update(column, gorm.Expr(column+"+1")).Error
}
func (w *associationWorker) failItem(i types.AssociationRunItem, state, reason string) error {
	return w.commit(func(tx *gorm.DB) error { return w.finishItem(tx, i, state, reason) })
}
func (w *associationWorker) page(db *gorm.DB, item types.AssociationRunItem) (*wikiCandidate, error) {
	var page types.WikiPage
	if err := db.Where("id=? AND knowledge_base_id=?", item.ObjectID, w.kb.ID).Take(&page).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errAssociationConflict
		}
		return nil, err
	}
	if associationPageRevision(page) != item.Revision {
		return nil, errAssociationConflict
	}
	return (retrievalScope{kb: w.kb}).visiblePage(db, page)
}
func (w *associationWorker) buildVector(item types.AssociationRunItem) error {
	db := w.service.db.WithContext(w.ctx)
	c, err := w.page(db, item)
	if err != nil {
		return err
	}
	if c == nil {
		return w.failItem(item, "blocked", "source_unavailable")
	}
	encoded, err := w.embedPage(c.page)
	if err != nil {
		return err
	}
	return w.commit(func(tx *gorm.DB) error {
		fresh, err := w.page(tx, item)
		if err != nil {
			return err
		}
		if fresh == nil || fresh.hit.Fingerprint != c.hit.Fingerprint {
			return errAssociationConflict
		}
		return w.storeEmbedding(tx, item, fresh, encoded)
	})
}

type pageEmbedding struct {
	data           []byte
	model, failure string
	dimension      int
}

func (w *associationWorker) embedPage(page types.WikiPage) (pageEmbedding, error) {
	units := wikiUnits(page)
	if len(units) == 0 {
		return pageEmbedding{failure: "empty_page"}, nil
	}
	var vectors [][]float32
	var name string
	for retry := 0; retry < 3; retry++ {
		if retry > 0 {
			select {
			case <-w.ctx.Done():
				return pageEmbedding{}, w.ctx.Err()
			case <-time.After(time.Duration(retry) * time.Second):
			}
		}
		principal, e := w.authorize()
		if e != nil {
			return pageEmbedding{}, e
		}
		ctx, cancel := context.WithTimeout(principal, 90*time.Second)
		model, e := w.service.modelService.GetEmbeddingModel(ctx, w.kb.EmbeddingModelID)
		if e != nil || model == nil {
			cancel()
			continue
		}
		vectors, e = model.BatchEmbed(ctx, units)
		cancel()
		if e != nil || len(vectors) != len(units) {
			continue
		}
		dimension := len(vectors[0])
		if dimension == 0 || validateQueryEmbeddingDimension(model, dimension) != nil {
			return pageEmbedding{failure: "dimension_mismatch"}, nil
		}
		for _, v := range vectors {
			if len(v) != dimension {
				return pageEmbedding{failure: "dimension_mismatch"}, nil
			}
		}
		name = model.GetModelName()
		break
	}
	if name == "" {
		return pageEmbedding{failure: "embedding_failed"}, nil
	}
	data, err := json.Marshal(vectors)
	if err != nil {
		return pageEmbedding{failure: "invalid_embedding"}, nil
	}

	return pageEmbedding{model: name, data: data, dimension: len(vectors[0])}, nil
}

func (w *associationWorker) storeEmbedding(tx *gorm.DB, item types.AssociationRunItem, c *wikiCandidate, encoded pageEmbedding) error {
	if encoded.failure != "" {
		return w.finishItem(tx, item, "failed", encoded.failure)
	}
	key := wikiVectorKey(w.kb, c, wikiUnits(c.page), encoded.model, encoded.dimension)
	if err := tx.Exec("DELETE FROM wiki_retrieval_vectors WHERE kb=? AND page_id=?", w.kb.ID, item.ObjectID).Error; err != nil {
		return err
	}
	if err := tx.Exec("INSERT INTO wiki_retrieval_vectors(fingerprint,kb,page_id,vectors) VALUES(?,?,?,?)", key, w.kb.ID, item.ObjectID, string(encoded.data)).Error; err != nil {
		return err
	}
	return w.finishItem(tx, item, "succeeded", "")
}
