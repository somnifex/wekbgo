package service

import (
	"context"
	"errors"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/somnifex/wekbgo/internal/application/service/retriever"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
	secutils "github.com/somnifex/wekbgo/internal/utils"
	"golang.org/x/sync/errgroup"
)

// Multi-store searches run up to four groups concurrently, with a default
// timeout of 30 seconds per group.
const (
	defaultMultiStoreRetrieveTimeout = 30 * time.Second
	defaultMultiStoreFanoutLimit     = 4
)

type storeFailure struct {
	storeID string
	reason  string
}

type fanoutReport struct {
	failedStores []storeFailure
}

func (r *fanoutReport) add(storeID, reason string) {
	for _, failure := range r.failedStores {
		if failure.storeID == storeID {
			return
		}
	}
	r.failedStores = append(r.failedStores, storeFailure{storeID: storeID, reason: reason})
}

func (r *fanoutReport) merge(other fanoutReport) {
	for _, failure := range other.failedStores {
		r.add(failure.storeID, failure.reason)
	}
}

func (r fanoutReport) record(ctx context.Context) {
	for _, failure := range r.failedStores {
		types.ReportRetrievalStoreFailure(ctx, failure.storeID)
	}
}

func storeFailureReason(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	default:
		return "unavailable"
	}
}

// retrieveFromStores retrieves and validates each group's results and records
// store failures in the request report. A single group uses the caller's
// context directly. Multiple groups run with bounded concurrency and a
// per-group timeout. Mixed-engine results are normalized before fusion.
//
// A failed group does not cancel its siblings. An empty successful response
// counts as success. If every group fails, retrieval returns an unavailable
// error. Parent cancellation takes priority.
//
// The concurrency limit does not configure the shared GORM connection pool.
// Size DB_MAX_OPEN_CONNS against the PostgreSQL max_connections budget.
func (s *knowledgeBaseService) retrieveFromStores(
	ctx context.Context,
	groups []*storeGroup,
	normalizer retriever.ScoreNormalizer,
) ([]*types.RetrieveResult, error) {
	results, report, err := s.retrieveFromStoresWithReport(ctx, groups, normalizer)
	report.record(ctx)
	return results, err
}

func (s *knowledgeBaseService) retrieveFromStoresWithReport(
	ctx context.Context,
	groups []*storeGroup,
	normalizer retriever.ScoreNormalizer,
) ([]*types.RetrieveResult, fanoutReport, error) {
	var report fanoutReport
	if ctx.Err() != nil {
		return nil, report, ctx.Err()
	}
	if len(groups) == 0 {
		return nil, report, nil
	}
	run := func(ctx context.Context, group *storeGroup) ([]*types.RetrieveResult, fanoutReport, error) {
		local := *group
		local.validateHits = s.currentHits
		return retrieveGroup(ctx, &local)
	}
	if len(groups) == 1 {
		out, groupReport, err := run(ctx, groups[0])
		if ctx.Err() != nil {
			return nil, report, ctx.Err()
		}
		if err != nil {
			groupReport.add(groups[0].StoreID, storeFailureReason(err))
			return nil, groupReport, apperrors.NewVectorStoreUnavailableError("vector retrieval unavailable")
		}
		return out, groupReport, nil
	}

	timeout := multiStoreRetrieveTimeout()

	var (
		mu  sync.Mutex
		all []*types.RetrieveResult
	)
	var g errgroup.Group
	successes := 0
	g.SetLimit(defaultMultiStoreFanoutLimit)

	for i := range groups {
		if ctx.Err() != nil {
			break
		}
		grp := groups[i]
		g.Go(func() error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			gcCtx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			res, groupReport, err := run(gcCtx, grp)
			mu.Lock()
			defer mu.Unlock()
			report.merge(groupReport)
			if err != nil {
				report.add(grp.StoreID, storeFailureReason(err))
				logger.WarnWithFields(ctx, logger.Fields{
					"kb_count":   len(grp.KBIDs),
					"store_kind": storeKindLabel(grp.StoreID),
					"reason":     storeFailureReason(err),
				}, "multi-store retrieve failed")
				return nil
			}
			successes++
			all = append(all, res...)
			return nil
		})
	}
	_ = g.Wait()
	if ctx.Err() != nil {
		return nil, fanoutReport{}, ctx.Err()
	}
	if successes == 0 {
		return nil, report, apperrors.NewVectorStoreUnavailableError("vector retrieval unavailable")
	}

	// Apply normalizer only when results span >1 distinct engine type.
	// Same-engine results keep their native scale — raw scores produced by
	// the same engine are directly comparable.
	if hasMixedEngineTypes(all) {
		seenUnknown := make(map[types.RetrieverEngineType]struct{})
		for _, rr := range all {
			for _, hit := range rr.Results {
				hit.Score = normalizer.Normalize(
					ctx, hit.Score, rr.RetrieverType, rr.RetrieverEngineType)
			}
			if !isKnownEngineType(rr.RetrieverEngineType) {
				if _, dup := seenUnknown[rr.RetrieverEngineType]; !dup {
					seenUnknown[rr.RetrieverEngineType] = struct{}{}
					// Engine type strings can originate from operator
					// configuration; sanitize before logging to defeat
					// CR/LF/tab log injection.
					logger.WarnWithFields(ctx, logger.Fields{
						"engine_type": secutils.SanitizeForLog(string(rr.RetrieverEngineType)),
					}, "score normalizer: unknown engine type, applying clamp01 fallback")
				}
			}
		}
	}
	if ctx.Err() != nil {
		return nil, fanoutReport{}, ctx.Err()
	}
	return all, report, nil
}

// retrieveGroup verifies and refills each pool before applying image rules.
func retrieveGroup(ctx context.Context, g *storeGroup) ([]*types.RetrieveResult, fanoutReport, error) {
	params := paramsWithTopK(g)
	res, err := retrieveObservedImagePool(ctx, g, params, "initial")
	res, report, err := retainPartialResults(ctx, g, res, err)
	if err != nil {
		return nil, report, err
	}
	g.reportFailure = func(err error) { report.add(g.StoreID, storeFailureReason(err)) }
	if err := validateAndRefill(ctx, g, params, res); err != nil {
		return nil, report, err
	}
	for _, rr := range res {
		if rr != nil {
			out := summarizeImagePool(rr, g)
			out["retriever"], out["kb_ids"] = rr.RetrieverType, g.KBIDs
			recordImageRecallDecision(ctx, "filter_decision", rr.RetrieverType, out)
		}
	}
	filterImageHits(res, g)
	return res, report, ctx.Err()
}

// retainPartialResults keeps results that arrive together with an error.
//
// CompositeRetrieveEngine returns a non-nil error alongside results when a
// retriever leg or collection fails but other retrievals succeed. Dropping the
// results would turn a degraded store into a total search failure and lose the
// evidence that was retrieved; returning them without a trace would let callers
// treat an incomplete answer as complete. The report retains the failure while
// the results remain usable. Failures with no results remain fatal.
func retainPartialResults(
	ctx context.Context, g *storeGroup, res []*types.RetrieveResult, err error,
) ([]*types.RetrieveResult, fanoutReport, error) {
	var report fanoutReport
	if ctx.Err() != nil {
		return nil, report, ctx.Err()
	}
	if err == nil {
		for _, rr := range res {
			if rr != nil && rr.Error != nil {
				err = rr.Error
				break
			}
		}
	}
	if err == nil || len(res) == 0 {
		return res, report, err
	}
	report.add(g.StoreID, storeFailureReason(err))
	logger.WarnWithFields(ctx, logger.Fields{
		"kb_count":    len(g.KBIDs),
		"store_kind":  storeKindLabel(g.StoreID),
		"result_sets": len(res),
		"reason":      storeFailureReason(err),
	}, "retrieve returned partial results")
	return res, report, nil
}

// paramsWithTopK copies BaseParams into a fresh slice so iterative FAQ
// retries can change retrieval depth without mutating in-flight requests.
// Image recall may also widen the document vector pool and lower its threshold.
//
// Reference fields are shallow-copied. Retrievers must treat shared slices
// and maps as read-only, including the embedding used by concurrent searches.
func paramsWithTopK(g *storeGroup) []types.RetrieveParams {
	out := make([]types.RetrieveParams, len(g.BaseParams))
	for i, p := range g.BaseParams {
		p.TopK = g.TopK
		if g.imageRecall() {
			p = withImageRecall(p)
		}
		out[i] = p
	}
	return out
}

// hasMixedEngineTypes returns true if results span 2+ distinct
// RetrieverEngineType values. Empty/zero values count as their own bucket.
func hasMixedEngineTypes(results []*types.RetrieveResult) bool {
	if len(results) < 2 {
		return false
	}
	first := results[0].RetrieverEngineType
	for _, r := range results[1:] {
		if r.RetrieverEngineType != first {
			return true
		}
	}
	return false
}

// isKnownEngineType reports whether the given engine type has a
// hard-coded normalization entry in EngineAwareNormalizer. Used by the
// caller of Normalize to deduplicate "unknown engine" WARN logs per
// request.
func isKnownEngineType(t types.RetrieverEngineType) bool {
	switch t {
	case types.ElasticsearchRetrieverEngineType,
		types.ElasticFaissRetrieverEngineType,
		types.MilvusRetrieverEngineType,
		types.PostgresRetrieverEngineType,
		types.QdrantRetrieverEngineType,
		types.WeaviateRetrieverEngineType,
		types.SQLiteRetrieverEngineType,
		types.InfinityRetrieverEngineType,
		types.TencentVectorDBRetrieverEngineType,
		types.DorisRetrieverEngineType:
		return true
	}
	return false
}

// multiStoreRetrieveTimeout reads MULTI_STORE_RETRIEVE_TIMEOUT_SEC; falls
// back to defaultMultiStoreRetrieveTimeout (30s) on absence, parse error,
// or non-positive values.
func multiStoreRetrieveTimeout() time.Duration {
	raw := os.Getenv("MULTI_STORE_RETRIEVE_TIMEOUT_SEC")
	if raw == "" {
		return defaultMultiStoreRetrieveTimeout
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return defaultMultiStoreRetrieveTimeout
	}
	return time.Duration(n) * time.Second
}

// storeKindLabel returns "env" or "bound" for log fields. Never echoes the
// raw store UUID.
func storeKindLabel(storeID string) string {
	if storeID == "" {
		return "env"
	}
	return "bound"
}
