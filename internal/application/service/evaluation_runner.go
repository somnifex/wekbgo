package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"time"
)

func (s *knowledgeBaseService) evaluationCorpus(ctx context.Context, kb string) (string, error) {
	db := s.db.WithContext(ctx)
	h := sha256.New()
	for _, query := range []string{
		"SELECT id,embedding_model_id,updated_at FROM knowledge_bases WHERE id=? AND deleted_at IS NULL",
		"SELECT id,updated_at,enable_status,parse_status FROM knowledges WHERE knowledge_base_id=? AND deleted_at IS NULL AND NOT version_stage ORDER BY id",
		"SELECT id,updated_at,content_revision,is_enabled FROM chunks WHERE knowledge_base_id=? AND deleted_at IS NULL ORDER BY id",
		"SELECT id,version,contribution_version,updated_at FROM wiki_pages WHERE knowledge_base_id=? AND deleted_at IS NULL ORDER BY id",
		"SELECT doc,generation,chunk_id,done FROM graph_build_chunks WHERE kb=? ORDER BY doc,chunk_id",
		"SELECT id,left_revision,right_revision,left_generation,right_generation FROM graph_entity_mappings WHERE kb=? ORDER BY id"} {
		rows, e := db.Raw(query, kb).Rows()
		if e != nil {
			return "", e
		}
		cols, e := rows.Columns()
		if e != nil {
			rows.Close()
			return "", e
		}
		values := make([]any, len(cols))
		for i := range values {
			values[i] = new(any)
		}
		for rows.Next() {
			if e = rows.Scan(values...); e != nil {
				rows.Close()
				return "", e
			}
			if e = json.NewEncoder(h).Encode(values); e != nil {
				rows.Close()
				return "", e
			}
		}
		rows.Close()
		if e = rows.Err(); e != nil {
			return "", e
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func evalScope(run types.RetrievalRun) access.TaskScope {
	return access.TaskScope{Kind: types.TypeRetrievalEvaluation, SourceID: run.KB, ID: run.ID}
}
func evalPayload(run types.RetrievalRun) []byte {
	data, _ := json.Marshal([]any{run.ID, run.KB, run.Dataset, run.Version, run.Config, run.Corpus})
	return data
}

// The database row doubles as the outbox. Only a lease holder may commit an answer.
func (s *knowledgeBaseService) DispatchEvaluations(ctx context.Context) {
	db := s.db.WithContext(ctx)
	var ids []string
	now := time.Now().Unix()
	if db.Model(&types.RetrievalRun{}).Where("state IN ('pending','running') AND lease<=?", now).Order("created").Limit(8).Pluck("id", &ids).Error != nil {
		return
	}
	for _, id := range ids {
		res := db.Model(&types.RetrievalRun{}).Where("id=? AND state IN ('pending','running') AND lease<=?", id, now).Updates(map[string]any{"state": "pending", "lease": now + 90, "epoch": gorm.Expr("epoch+1")})
		if res.RowsAffected != 1 {
			continue
		}
		_, err := s.asynqClient.Enqueue(asynq.NewTask(types.TypeRetrievalEvaluation, []byte(id)), asynq.Timeout(30*time.Minute), asynq.MaxRetry(1))
		if err != nil {
			db.Model(&types.RetrievalRun{}).Where("id=? AND state='pending' AND lease=?", id, now+90).Update("lease", now+15)
		}
	}
}
func (s *knowledgeBaseService) ProcessRetrievalEvaluation(ctx context.Context, t *asynq.Task) error {
	db := s.db.WithContext(ctx)
	var run types.RetrievalRun
	if e := db.Where("id=?", string(t.Payload())).Take(&run).Error; e != nil {
		return e
	}
	if run.State != "pending" {
		return nil
	}
	claim := db.Model(&types.RetrievalRun{}).Where("id=? AND state='pending' AND epoch=?", run.ID, run.Epoch).Updates(map[string]any{"state": "running", "lease": time.Now().Unix() + 120})
	if claim.RowsAffected != 1 {
		return claim.Error
	}
	current := func(tx *gorm.DB) *gorm.DB {
		return tx.Model(&types.RetrievalRun{}).Where("id=? AND state='running' AND epoch=?", run.ID, run.Epoch)
	}
	finish := func(state string) error { return current(db).Update("state", state).Error }
	resume := func() (context.Context, error) { return access.ResumeTask(ctx, s.db, evalScope(run), evalPayload(run)) }
	if _, e := resume(); e != nil {
		return finish("permission_revoked")
	}
	var dataset types.RetrievalDataset
	var config types.UnifiedQuery
	if db.Where("kb=? AND id=? AND version=?", run.KB, run.Dataset, run.Version).Take(&dataset).Error != nil || json.Unmarshal([]byte(dataset.Questions), &dataset.Items) != nil || json.Unmarshal([]byte(run.Config), &config) != nil {
		return finish("failed")
	}
	for i := run.Finished; i < len(dataset.Items); i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if current(db).Update("lease", time.Now().Unix()+120).RowsAffected != 1 {
			return nil
		}
		principal, e := resume()
		if e != nil {
			return finish("permission_revoked")
		}
		item := dataset.Items[i]
		q := config
		q.Query = item.Search.Query
		if len(item.Search.Graph.Starts) > 0 {
			q.Graph.Starts = item.Search.Graph.Starts
			q.Graph.Intersection = item.Search.Graph.Intersection
		}
		if item.Search.Graph.Target != "" {
			q.Graph.Target = item.Search.Graph.Target
		}
		if len(item.Search.Graph.Relations) > 0 {
			q.Graph.Relations = item.Search.Graph.Relations
		}
		if item.Search.Graph.Direction != "" {
			q.Graph.Direction = item.Search.Graph.Direction
		}
		q.KBs = []string{run.KB}
		q.Diagnostics = false
		if len(item.Search.Documents) > 0 {
			q.Documents = item.Search.Documents
		}
		start := time.Now()
		limited, cancel := context.WithTimeout(principal, 60*time.Second)
		out, err := s.UnifiedSearch(limited, q)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, e = resume(); e != nil {
			return finish("permission_revoked")
		}
		answer := types.RetrievalAnswer{Position: i, Kind: item.Kind, Millis: time.Since(start).Milliseconds(), State: "failed", NoAnswer: item.NoAnswer}
		if err == nil {
			answer.State = "ok"
			if out.Partial {
				answer.State = "partial"
			}
			answer.Truncated = out.Truncated
			for _, v := range out.Status {
				if v != "ok" {
					answer.Degraded = true
				}
			}
			ids := item.Ranked(out)
			if item.Kind != "target" {
				answer.IDs = ids
			}
			answer.Metrics = map[int]types.RankingMetrics{}
			for _, k := range []int{1, 3, 5, 10} {
				answer.Metrics[k] = types.ScoreRanking(ids, item.Expected, k)
			}
		}
		body, e := json.Marshal(answer)
		if e != nil {
			return e
		}
		e = db.Transaction(func(tx *gorm.DB) error {
			change := current(tx).Where("finished=?", i).Update("finished", i+1)
			if change.Error != nil {
				return change.Error
			}
			if change.RowsAffected != 1 {
				return context.Canceled
			}
			return tx.Exec("INSERT INTO retrieval_answers(run_id,position,answer) VALUES(?,?,?)", run.ID, i, string(body)).Error
		})
		if e == context.Canceled {
			return nil
		}
		if e != nil {
			return e
		}
	}
	corpus, e := s.evaluationCorpus(ctx, run.KB)
	if e != nil {
		return e
	}
	if corpus != run.Corpus {
		return finish("corpus_changed")
	}
	if _, e = resume(); e != nil {
		return finish("permission_revoked")
	}
	answers, e := evaluationAnswers(db, run.ID)
	if e != nil {
		return e
	}
	for _, a := range answers {
		if a.State == "ok" || a.State == "partial" {
			return finish("completed")
		}
	}
	return finish("failed")
}
