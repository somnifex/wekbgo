package container

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/somnifex/wekbgo/internal/application/service/retriever"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
)

func newWeaviateFactoryStore(t *testing.T) (types.VectorStore, *atomic.Int32) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	grpcServer := grpc.NewServer()
	healthServer := health.NewServer()
	healthServer.SetServingStatus("", grpc_health_v1.HealthCheckResponse_SERVING)
	grpc_health_v1.RegisterHealthServer(grpcServer, healthServer)
	go func() { _ = grpcServer.Serve(listener) }()
	t.Cleanup(grpcServer.Stop)

	closed := new(atomic.Int32)
	httpServer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/.well-known/ready":
			w.WriteHeader(http.StatusOK)
		case "/v1/meta":
			_, _ = fmt.Fprint(w, "{\"version\":\"1.37.3\"}")
		default:
			http.NotFound(w, r)
		}
	}))
	httpServer.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			closed.Add(1)
		}
	}
	httpServer.Start()
	t.Cleanup(httpServer.Close)
	t.Setenv("SSRF_WHITELIST_EXTRA", "127.0.0.1")

	store := types.VectorStore{ID: "00000000-0000-0000-0000-000000000095", EngineType: types.WeaviateRetrieverEngineType}
	store.ConnectionConfig = types.ConnectionConfig{
		Host: strings.TrimPrefix(httpServer.URL, "http://"), Scheme: "http", GrpcAddress: listener.Addr().String(),
	}
	return store, closed
}

func TestCreateWeaviateEngineTransfersHTTPTransportOwnership(t *testing.T) {
	store, closed := newWeaviateFactoryStore(t)
	engine, err := NewEngineFactory(nil, nil, nil)(t.Context(), store)
	require.NoError(t, err)
	managed, ok := engine.(*managedEngine)
	require.True(t, ok, "Weaviate engine must own its HTTP transport")
	t.Cleanup(func() { _ = managed.Close() })
	require.Equal(t, types.WeaviateRetrieverEngineType, engine.EngineType())
	require.Zero(t, closed.Load(), "factory must leave its returned engine's transport open")
	require.NoError(t, managed.Close())
	require.Eventually(t, func() bool { return closed.Load() > 0 }, time.Second, time.Millisecond,
		"closing the managed engine must close its idle HTTP connection")
}

func TestWeaviateRegistryReplacementAndRemovalCloseOwnedTransports(t *testing.T) {
	store, oldClosed := newWeaviateFactoryStore(t)
	replacement, newClosed := newWeaviateFactoryStore(t)
	factory := NewEngineFactory(nil, nil, nil)
	oldEngine, err := factory(t.Context(), store)
	require.NoError(t, err)
	newEngine, err := factory(t.Context(), replacement)
	require.NoError(t, err)
	registry := retriever.NewRetrieveEngineRegistry(nil, nil).(*retriever.RetrieveEngineRegistry)
	t.Cleanup(func() { registry.UnregisterByStoreID(store.ID) })
	registry.RegisterWithStoreID(store.ID, oldEngine)
	registry.RegisterWithStoreID(store.ID, newEngine)
	require.Eventually(t, func() bool { return oldClosed.Load() > 0 }, time.Second, time.Millisecond,
		"replacing a store must close the retired Weaviate transport")
	require.Zero(t, newClosed.Load(), "replacement must retain ownership of its own transport")
	registry.UnregisterByStoreID(store.ID)
	require.Eventually(t, func() bool { return newClosed.Load() > 0 }, time.Second, time.Millisecond,
		"unregistering a store must close its current Weaviate transport")
}

type weaviateFactoryStoreRepository struct {
	interfaces.VectorStoreRepository
	store types.VectorStore
}

func (r weaviateFactoryStoreRepository) GetByID(context.Context, string) (*types.VectorStore, error) {
	return &r.store, nil
}

func TestWeaviateRegistryClosesLateBuildAfterRemoval(t *testing.T) {
	store, closed := newWeaviateFactoryStore(t)
	factory := NewEngineFactory(nil, nil, nil)
	built := make(chan error, 1)
	release := make(chan struct{}, 1)
	defer close(release)
	registry := retriever.NewRetrieveEngineRegistry(weaviateFactoryStoreRepository{store: store},
		func(ctx context.Context, store types.VectorStore) (interfaces.RetrieveEngineService, error) {
			engine, err := factory(ctx, store)
			built <- err
			if err == nil {
				select {
				case <-release:
				case <-ctx.Done():
				}
			}
			return engine, err
		}).(*retriever.RetrieveEngineRegistry)
	t.Cleanup(func() { registry.UnregisterByStoreID(store.ID) })
	done := make(chan error, 1)
	go func() {
		_, err := registry.GetOrLoadByStoreID(context.Background(), store.ID)
		done <- err
	}()
	select {
	case err := <-built:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Weaviate factory did not complete its probes")
	}
	require.Zero(t, closed.Load(), "unpublished engine must retain its HTTP transport")
	registry.UnregisterByStoreID(store.ID)
	release <- struct{}{}
	select {
	case err := <-done:
		require.ErrorIs(t, err, retriever.ErrVectorStoreUnavailable)
	case <-time.After(5 * time.Second):
		t.Fatal("late Weaviate build did not finish")
	}
	require.Eventually(t, func() bool { return closed.Load() > 0 }, time.Second, time.Millisecond,
		"discarding a late build must close its Weaviate transport")
	_, err := registry.GetByStoreID(store.ID)
	require.Error(t, err, "a late build must not restore a removed store")
}
