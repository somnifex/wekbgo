package retriever

import (
	"context"
	"errors"
	"slices"

	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

var (
	ErrVectorStoreNotFound = errors.New("vector store not available")

	// ErrVectorStoreUnavailable is returned when the store exists but its
	// engine could not be produced right now — the metadata database was
	// unreachable, or building the engine failed against a backend that may
	// simply be down. Async workers should retry rather than discard the task,
	// which is why this is a separate sentinel: reporting it as not-found
	// would turn a passing outage into permanently dropped work. It carries no
	// detail because the underlying errors embed endpoints and credentials;
	// the cause is logged where it happens.
	ErrVectorStoreUnavailable = errors.New("vector store engine unavailable")

	ErrVectorStoreForbidden = errors.New("vector store access denied")
)

type StoreAvailability interface {
	StoreAvailable(ctx context.Context, storeID string) (bool, error)
}

func VerifyBinding(
	ctx context.Context,
	registry interfaces.RetrieveEngineRegistry,
	ownership StoreAvailability,

	storeID string,
) error {
	owned, err := ownership.StoreAvailable(ctx, storeID)
	if err != nil {
		return err
	}
	if !owned {
		return ErrVectorStoreForbidden
	}
	if _, err := registry.GetOrLoadByStoreID(ctx, storeID); err != nil {
		return classifyLookupError(err)
	}
	return nil
}

// classifyLookupError narrows an engine-lookup failure to what the caller is
// allowed to see, while preserving the distinction that decides whether work
// gets retried or discarded. Context errors and the store sentinels pass
// through; anything unexpected is reported as retryable, because treating an
// unknown failure as permanent is what silently drops work.
func classifyLookupError(err error) error {
	switch {
	case isContextError(err),
		errors.Is(err, ErrVectorStoreNotFound),
		errors.Is(err, ErrVectorStoreUnavailable),
		errors.Is(err, ErrVectorStoreForbidden):
		return err
	default:
		return ErrVectorStoreUnavailable
	}
}

// isContextError reports whether err is the caller giving up rather than a
// verdict about the store. The distinction matters because async workers treat
// the store sentinels as permanent and stop retrying, so a cancelled or
// timed-out request must not be reported as one.
func isContextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func CreateRetrieveEngineForKB(
	ctx context.Context,
	registry interfaces.RetrieveEngineRegistry,
	ownership StoreAvailability,

	vectorStoreID *string,
) (*CompositeRetrieveEngine, error) {
	// Normalize nil and empty-string pointer to "unbound" so that callers
	// cannot accidentally route an empty UUID into GetByStoreID.
	if vectorStoreID == nil || *vectorStoreID == "" {
		return NewCompositeRetrieveEngine(registry, types.GetDefaultRetrieverEngines())
	}

	return resolveBoundEngine(ctx, registry, ownership, *vectorStoreID)
}

func CreateRetrieveEngineFromPayload(
	ctx context.Context,
	registry interfaces.RetrieveEngineRegistry,
	ownership StoreAvailability,

	effectiveEngines []types.RetrieverEngineParams,
	vectorStoreID *string,
) (*CompositeRetrieveEngine, error) {
	if vectorStoreID == nil || *vectorStoreID == "" {
		return NewCompositeRetrieveEngine(registry, effectiveEngines)
	}

	return resolveBoundEngine(ctx, registry, ownership, *vectorStoreID)
}

// resolveBoundEngine is the shared ownership-verified lookup path used by
// both CreateRetrieveEngineForKB and CreateRetrieveEngineFromPayload. It
// returns sentinel errors so that handlers can classify them (for example,
// async workers convert Forbidden/NotFound into asynq.SkipRetry).
func resolveBoundEngine(
	ctx context.Context,
	registry interfaces.RetrieveEngineRegistry,
	ownership StoreAvailability,

	storeID string,
) (*CompositeRetrieveEngine, error) {
	owned, err := ownership.StoreAvailable(ctx, storeID)
	if err != nil {
		// This lookup queries the database with the caller's context, so it is
		// where a shutdown or a disconnect is usually noticed first. Reporting
		// that as a store verdict would let async workers discard work that
		// only needs running again.
		if isContextError(err) {
			return nil, err
		}
		// Infrastructure failure — record the raw error for operators but
		// do not leak internals to the caller. The store itself may be fine,
		// so this is retryable rather than not-found.
		logger.ErrorWithFields(ctx, err, map[string]interface{}{

			"store_id": storeID,
			"reason":   "ownership lookup failed",
		})
		return nil, ErrVectorStoreUnavailable
	}
	if !owned {
		logger.Warnf(ctx,
			"[retriever.factory] configured vector store unavailable: %s",
			storeID)
		return nil, ErrVectorStoreForbidden
	}

	svc, err := registry.GetOrLoadByStoreID(ctx, storeID)
	if err != nil {
		if isContextError(err) {
			return nil, err
		}
		logger.ErrorWithFields(ctx, err, map[string]interface{}{

			"store_id": storeID,
			"reason":   "store engine could not be resolved",
		})
		return nil, classifyLookupError(err)
	}

	return &CompositeRetrieveEngine{
		engineInfos: []*engineInfo{{
			retrieveEngine: svc,
			retrieverType:  slices.Clone(svc.Support()),
		}},
	}, nil
}
