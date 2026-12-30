package types

import (
	"context"
	"sync"
)

const RetrievalIncompleteStoreFailure = "store_failure"

type retrievalReportKey struct{}

// RetrievalReport accumulates failures across concurrent searches and FAQ
// retries in one request. Store keys remain private and are never serialized.
type RetrievalReport struct {
	mu           sync.Mutex
	failedStores map[string]struct{}
}

// WithRetrievalReport shares the request's report with nested search calls.
func WithRetrievalReport(ctx context.Context) (context.Context, *RetrievalReport) {
	if report, ok := ctx.Value(retrievalReportKey{}).(*RetrievalReport); ok {
		return ctx, report
	}
	return NewRetrievalReport(ctx)
}

// NewRetrievalReport isolates a leg or evaluation item from parent failures.
func NewRetrievalReport(ctx context.Context) (context.Context, *RetrievalReport) {
	report := &RetrievalReport{failedStores: make(map[string]struct{})}
	return context.WithValue(ctx, retrievalReportKey{}, report), report
}

// ReportRetrievalStoreFailure records a private store identity, deduplicating
// repeated failures from multiple retriever legs, FAQ retries or priority tags.
func ReportRetrievalStoreFailure(ctx context.Context, storeKey string) {
	report, ok := ctx.Value(retrievalReportKey{}).(*RetrievalReport)
	if !ok {
		return
	}
	report.mu.Lock()
	defer report.mu.Unlock()
	report.failedStores[storeKey] = struct{}{}
}

// Apply copies safe diagnostics without replacing rerank metadata.
func (r *RetrievalReport) Apply(meta *RetrievalMeta) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.failedStores) > 0 {
		meta.Partial = true
		meta.FailedStoreCount = max(meta.FailedStoreCount, len(r.failedStores))
		meta.IncompleteReason = RetrievalIncompleteStoreFailure
	}
}
