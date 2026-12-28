package retriever

import (
	"context"
	"errors"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type trackedClient struct {
	mockEngineService
	closed int
}

func (c *trackedClient) Close() error { c.closed++; return nil }
func TestStoreCapabilitiesSeparateSameEngineInstances(t *testing.T) {
	registry := newRehydratingRegistry(nil)
	env := types.VectorStore{ID: "__env_elasticsearch_v7__", EngineType: types.ElasticsearchRetrieverEngineType}
	managed := types.VectorStore{ID: rehydrateStoreID, EngineType: env.EngineType}
	require.NoError(t, registry.Register(&fakeEngine{engineType: env.EngineType, support: []types.RetrieverType{types.KeywordsRetrieverType}}))
	registry.RegisterWithStoreID(managed.ID, &fakeEngine{engineType: env.EngineType, support: []types.RetrieverType{types.KeywordsRetrieverType, types.VectorRetrieverType}})
	require.Equal(t, types.RetrievalCapabilities{Keyword: true}, StoreCapabilities(registry, &env))
	require.Equal(t, types.RetrievalCapabilities{Keyword: true, Vector: true}, StoreCapabilities(registry, &managed))
	registry.UnregisterByStoreID(managed.ID)
	require.Zero(t, StoreCapabilities(registry, &managed))
	require.True(t, StoreCapabilities(registry, &env).Keyword)
}

func TestRegistryStaleBuildReleasesOnlyRetiredClients(t *testing.T) {
	start, release := make(chan struct{}), make(chan struct{})
	old, newer, sibling := &trackedClient{}, &trackedClient{}, &trackedClient{}
	reg := newRehydratingRegistry(func(context.Context, types.VectorStore) (interfaces.RetrieveEngineService, error) {
		close(start)
		<-release
		return old, nil
	})
	done := make(chan error, 1)
	reg.RegisterWithStoreID("other", sibling)
	go func() { _, err := reg.GetOrLoadByStoreID(context.Background(), rehydrateStoreID); done <- err }()
	<-start
	reg.RegisterWithStoreID(rehydrateStoreID, newer)
	close(release)
	require.ErrorIs(t, <-done, ErrVectorStoreUnavailable)
	require.Equal(t, 1, old.closed)
	current, err := reg.GetByStoreID(rehydrateStoreID)
	require.NoError(t, err)
	require.Same(t, newer, current)
	reg.UnregisterByStoreID(rehydrateStoreID)
	reg.markBuildFailed(rehydrateStoreID, 0)
	require.False(t, reg.inFailureCooldown(rehydrateStoreID))
	require.Equal(t, 1, newer.closed)
	require.Zero(t, sibling.closed)
	_, err = reg.GetOrLoadByStoreID(context.Background(), "__env_qdrant__")
	require.ErrorIs(t, err, ErrVectorStoreNotFound)
}

type sameEngineStores struct {
	interfaces.VectorStoreRepository
}

func (sameEngineStores) GetByID(_ context.Context, id string) (*types.VectorStore, error) {
	return &types.VectorStore{ID: id, EngineType: types.ElasticsearchRetrieverEngineType}, nil
}

func TestRegistryFailureIsolation(t *testing.T) {
	const sibling = "00000000-0000-0000-0000-0000000000bb"
	failed := rehydrateStoreID
	reg := newRehydratingRegistry(func(_ context.Context, store types.VectorStore) (interfaces.RetrieveEngineService, error) {
		if store.ID == failed {
			return nil, errors.New("offline")
		}
		return &trackedClient{mockEngineService: mockEngineService{engineType: store.EngineType}}, nil
	})
	reg.repo = sameEngineStores{}
	for _, pair := range [][2]string{{rehydrateStoreID, sibling}, {sibling, rehydrateStoreID}} {
		failed = pair[0]
		reg.UnregisterByStoreID(failed)
		client, err := reg.GetOrLoadByStoreID(t.Context(), failed)
		require.ErrorIs(t, err, ErrVectorStoreUnavailable)
		require.Nil(t, client)
		require.True(t, reg.inFailureCooldown(failed))
		reg.UnregisterByStoreID(pair[1])
		active, err := reg.GetOrLoadByStoreID(t.Context(), pair[1])
		require.NoError(t, err)
		require.Equal(t, types.ElasticsearchRetrieverEngineType, active.EngineType())
		_, err = reg.GetOrLoadByStoreID(t.Context(), failed)
		require.ErrorIs(t, err, ErrVectorStoreUnavailable)
		current, err := reg.GetByStoreID(pair[1])
		require.NoError(t, err)
		require.Same(t, active, current)
	}
}
