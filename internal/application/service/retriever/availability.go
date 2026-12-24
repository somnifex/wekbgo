package retriever

import (
	"context"

	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

type vectorStoreAvailability struct {
	repo interfaces.VectorStoreRepository
}

// NewVectorStoreAvailability returns the production
// StoreAvailability implementation backed by VectorStoreRepository.
func NewVectorStoreAvailability(repo interfaces.VectorStoreRepository) StoreAvailability {
	return &vectorStoreAvailability{repo: repo}
}

func (o *vectorStoreAvailability) StoreAvailable(ctx context.Context, storeID string) (bool, error) {
	store, err := o.repo.GetByID(ctx, storeID)
	if err != nil {
		return false, err
	}
	return store != nil, nil
}
