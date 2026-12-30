package service

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/somnifex/wekbgo/internal/application/access"
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
	"slices"
	"strings"
	"time"
)

func (s *knowledgeBaseService) Evaluation(ctx context.Context, kb, op, id string, in types.EvaluationInput) (any, error) {
	allowed := func(a policy.Action) bool { ok, e := access.CheckPolicy(ctx, kb, a); return e == nil && ok }
	denied := apperrors.NewForbiddenError("evaluation access denied")
	invalid := apperrors.NewBadRequestError("invalid evaluation request")
	missing := apperrors.NewNotFoundError("evaluation not found")
	if !allowed(policy.SearchExecute) || !allowed(policy.EvaluationView) || types.AuthorizeAPIKeyKnowledgeBases(ctx, kb) != nil {
		return nil, denied
	}
	if key, ok := types.APIKeyScopeFromContext(ctx); ok && (!key.HasCapability(types.APIKeyCapabilityRunEvaluations) || !key.HasCapability(types.APIKeyCapabilityRetrieve)) {
		return nil, denied
	}
	db := s.db.WithContext(ctx)
	var set types.RetrievalDataset
	dataset := func(key string, v int) error {
		query := db.Where("kb=? AND id=? AND NOT archived", kb, key)
		if v > 0 {
			query = query.Where("version=?", v)
		}
		if query.Order("version DESC").Take(&set).Error != nil {
			return missing
		}
		return json.Unmarshal([]byte(set.Questions), &set.Items)
	}
	switch op {
	case "datasets", "versions":
		list := []types.RetrievalDataset{}
		query := db.Select("kb,id,name,version").Where("kb=? AND NOT archived", kb)
		if op == "versions" {
			query = query.Where("id=?", id)
		} else {
			query = query.Where("version=(SELECT MAX(v.version) FROM retrieval_datasets v WHERE v.kb=retrieval_datasets.kb AND v.id=retrieval_datasets.id)")
		}
		e := query.Order("name,version DESC").Limit(500).Find(&list).Error
		return list, e
	case "dataset":
		e := dataset(id, in.Version)
		return set, e
	case "create", "update", "import", "delete":
		if !allowed(policy.EvaluationDataset) {
			return nil, denied
		}
		if op == "create" {
			set.ID = uuid.NewString()
			set.KB = kb
		} else {
			if e := dataset(id, 0); e != nil {
				return nil, e
			}
			if in.Version != 0 && set.Version != in.Version {
				return nil, apperrors.NewConflictError("dataset version changed")
			}
		}
		if op == "delete" {
			return true, db.Model(&types.RetrievalDataset{}).Where("kb=? AND id=?", kb, id).Update("archived", true).Error
		}
		if in.Name != "" {
			set.Name = strings.TrimSpace(in.Name)
		}
		if in.Items != nil {
			set.Items = in.Items
		}
		if set.Name == "" || len(set.Name) > 256 || len(set.Items) > 500 {
			return nil, invalid
		}
		for i, item := range set.Items {
			if len(item.Search.KBs) > 0 && !slices.Equal(item.Search.KBs, []string{kb}) {
				return nil, invalid
			}
			item.Search.KBs = []string{kb}
			if item.Search.Normalize() != nil || item.Ranked(&types.UnifiedResult{}) == nil || item.NoAnswer != (len(item.Expected) == 0) || len(item.Expected) > 100 {
				return nil, apperrors.NewBadRequestError(fmt.Sprintf("invalid item %d", i+1))
			}
			for j, v := range item.Expected {
				if len(v) > 1024 || slices.Contains(item.Expected[:j], v) {
					return nil, invalid
				}
				if strings.TrimSpace(v) == "" {
					return nil, invalid
				}
			}
		}
		data, e := json.Marshal(set.Items)
		if e != nil {
			return nil, e
		}
		set.Questions = string(data)
		set.Version++
		if e = db.Create(&set).Error; e != nil {
			return nil, apperrors.NewConflictError("dataset write failed")
		}
		return set, nil
	case "start":
		if !allowed(policy.EvaluationRun) {
			return nil, denied
		}
		if e := dataset(in.Dataset, in.Version); e != nil {
			return nil, e
		}
		if len(set.Items) == 0 {
			return nil, invalid
		}
		q := in.Search
		q.KBs = []string{kb}
		q.Query = set.Items[0].Search.Query
		if q.TopK < 0 || q.Graph.MaxPaths < 0 || q.Wiki.SeedLimit < 0 {
			return nil, invalid
		}
		q.TopK = max(q.TopK, 10)
		q.Graph.MaxPaths = max(q.Graph.MaxPaths, 10)
		q.Wiki.SeedLimit = max(q.Wiki.SeedLimit, 10)
		q.Diagnostics = false
		if q.Normalize() != nil || len(q.Documents) > 0 {
			return nil, invalid
		}
		q.Query = ""
		config, _ := json.Marshal(q)
		corpus, e := s.evaluationCorpus(ctx, kb)
		if e != nil {
			return nil, e
		}
		run := types.RetrievalRun{ID: uuid.NewString(), KB: kb, Dataset: set.ID, Version: set.Version, Total: len(set.Items), State: "pending", Config: string(config), Corpus: corpus, Created: time.Now().UnixMilli()}
		e = db.Transaction(func(tx *gorm.DB) error {
			if err := access.RecordTaskTx(ctx, tx, evalScope(run), evalPayload(run)); err != nil {
				return err
			}
			return tx.Create(&run).Error
		})
		if e != nil {
			return nil, e
		}
		s.DispatchEvaluations(ctx)
		return run, nil
	case "runs":
		list := []types.RetrievalRun{}
		e := db.Where("kb=?", kb).Order("created DESC").Limit(100).Find(&list).Error
		return list, e
	case "cancel":
		if !allowed(policy.EvaluationManage) {
			return nil, denied
		}
		change := db.Model(&types.RetrievalRun{}).Where("kb=? AND id=? AND state IN ('pending','running')", kb, id).Update("state", "canceled")
		if change.RowsAffected != 1 {
			return nil, missing
		}
		return true, nil
	case "compare":
		if len(in.Runs) != 2 {
			return nil, invalid
		}
		var runs []types.RetrievalRun
		if db.Where("kb=? AND id IN ? AND state='completed'", kb, in.Runs).Find(&runs).Error != nil || len(runs) != 2 || runs[0].Dataset != runs[1].Dataset || runs[0].Version != runs[1].Version || runs[0].Corpus != runs[1].Corpus {
			return nil, invalid
		}
		a, e := evaluationAnswers(db, runs[0].ID)
		if e != nil {
			return nil, e
		}
		b, e := evaluationAnswers(db, runs[1].ID)
		if e != nil {
			return nil, e
		}
		if len(a) != len(b) {
			return nil, invalid
		}
		var left, right []types.RetrievalAnswer
		for i, x := range a {
			if x.State == "ok" && b[i].State == "ok" && x.Position == b[i].Position && x.Kind == b[i].Kind {
				left = append(left, x)
				right = append(right, b[i])
			}
		}
		return map[string]any{"included": len(left), "excluded": len(a) - len(left), "reports": map[string]any{runs[0].ID: evaluationSummary(left), runs[1].ID: evaluationSummary(right)}}, nil
	case "report", "items", "export":
		if op == "export" && !allowed(policy.EvaluationExport) {
			return nil, denied
		}
		var run types.RetrievalRun
		if db.Where("kb=? AND id=?", kb, id).Take(&run).Error != nil {
			return nil, missing
		}
		answers, e := evaluationAnswers(db, id)
		if e != nil {
			return nil, e
		}
		if op == "items" {
			return answers, nil
		}
		var config types.UnifiedQuery
		_ = json.Unmarshal([]byte(run.Config), &config)
		return map[string]any{"run": run, "search": config, "summary": evaluationSummary(answers), "items": answers}, nil
	}
	return nil, invalid
}
func evaluationAnswers(db *gorm.DB, id string) ([]types.RetrievalAnswer, error) {
	var rows []string
	if e := db.Table("retrieval_answers").Where("run_id=?", id).Order("position").Pluck("answer", &rows).Error; e != nil {
		return nil, e
	}
	out := make([]types.RetrievalAnswer, len(rows))
	for i, row := range rows {
		if e := json.Unmarshal([]byte(row), &out[i]); e != nil {
			return nil, e
		}
	}
	return out, nil
}
func evaluationSummary(items []types.RetrievalAnswer) map[string]any {
	stats := map[string]int{}
	times := []int64{}
	metrics := map[string]types.RankingMetrics{}
	counts := map[string]int{}
	for _, row := range items {
		stats[row.State]++
		if row.Truncated {
			stats["truncated"]++
		}
		if row.Degraded {
			stats["degraded"]++
		}
		times = append(times, row.Millis)
		if row.State != "ok" {
			continue
		}
		if row.NoAnswer {
			stats["no_answer"]++
			if row.Metrics[10].FalsePositive {
				stats["false_positive"]++
			}
			continue
		}
		for k, m := range row.Metrics {
			key := fmt.Sprintf("%s@%d", row.Kind, k)
			v := metrics[key]
			v.Complete += m.Complete
			v.Hit += m.Hit
			v.Precision += m.Precision
			v.Recall += m.Recall
			v.RR += m.RR
			v.NDCG += m.NDCG
			metrics[key] = v
			counts[key]++
		}
	}
	for key, m := range metrics {
		n := float64(counts[key])
		m.Complete /= n
		m.Hit /= n
		m.Recall /= n
		m.Precision /= n
		m.RR /= n
		m.NDCG /= n
		metrics[key] = m
	}
	slices.Sort(times)
	if n := len(times); n > 0 {
		stats["p50_ms"] = int(times[(n-1)/2])
		stats["p95_ms"] = int(times[(95*n-1)/100])
	}
	coverage := float64(stats["ok"]) / float64(max(1, len(items)))
	return map[string]any{"coverage": coverage, "metrics": metrics, "counts": counts, "stats": stats}
}
