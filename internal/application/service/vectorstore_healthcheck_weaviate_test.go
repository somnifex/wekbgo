package service

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"github.com/weaviate/weaviate/entities/models"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
)

func startWeaviateHealthServer(t *testing.T, serving bool) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer()
	healthServer := health.NewServer()
	state := grpc_health_v1.HealthCheckResponse_NOT_SERVING
	if serving {
		state = grpc_health_v1.HealthCheckResponse_SERVING
	}
	healthServer.SetServingStatus("", state)
	grpc_health_v1.RegisterHealthServer(server, healthServer)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	return listener.Addr().String()
}

func startWeaviateHTTPServer(t *testing.T, readyStatus, metaStatus int, closed *atomic.Int32) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/.well-known/ready":
			w.WriteHeader(readyStatus)
		case "/v1/meta":
			w.WriteHeader(metaStatus)
			_, _ = fmt.Fprint(w, "{\"version\":\"1.37.3\"}")
		case "/v1/graphql":
			_, _ = fmt.Fprint(w, "{\"data\":{\"__typename\":\"Weaviate\"}}")
		case "/v1/batch/objects":
			_, _ = fmt.Fprint(w, "[]")
		default:
			http.NotFound(w, r)
		}
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			closed.Add(1)
		}
	}
	server.Start()
	t.Cleanup(server.Close)
	return server
}

func weaviateTestConfig(t *testing.T, server *httptest.Server, grpcAddress string) types.ConnectionConfig {
	t.Helper()
	t.Setenv("SSRF_WHITELIST_EXTRA", strings.TrimPrefix(server.URL, "http://")+",127.0.0.1")
	return types.ConnectionConfig{Host: strings.TrimPrefix(server.URL, "http://"), Scheme: "http", GrpcAddress: grpcAddress}
}

func TestOpenWeaviateClosesHTTPTransportOnProbeErrors(t *testing.T) {
	tests := []struct {
		name        string
		readyStatus int
		metaStatus  int
		grpcServing bool
		wantError   string
	}{
		{name: "ready", readyStatus: http.StatusServiceUnavailable, metaStatus: http.StatusOK, grpcServing: true, wantError: "Weaviate HTTP channel unavailable"},
		{name: "meta", readyStatus: http.StatusOK, metaStatus: http.StatusServiceUnavailable, grpcServing: true, wantError: "cannot read Weaviate metadata"},
		{name: "grpc health", readyStatus: http.StatusOK, metaStatus: http.StatusOK, grpcServing: false, wantError: "Weaviate gRPC query channel unavailable"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var closed atomic.Int32
			server := startWeaviateHTTPServer(t, tc.readyStatus, tc.metaStatus, &closed)
			grpcAddress := startWeaviateHealthServer(t, tc.grpcServing)
			config := weaviateTestConfig(t, server, grpcAddress)
			_, _, cleanup, err := OpenWeaviate(context.Background(), config)
			require.ErrorContains(t, err, tc.wantError)
			require.Nil(t, cleanup)
			require.Eventually(t, func() bool { return closed.Load() > 0 }, time.Second, time.Millisecond,
				"failed probe must close its idle HTTP connection")
		})
	}
}

func TestOpenWeaviateReturnsHTTPOnlyClientAndCleanup(t *testing.T) {
	var closed atomic.Int32
	server := startWeaviateHTTPServer(t, http.StatusOK, http.StatusOK, &closed)
	grpcAddress := startWeaviateHealthServer(t, true)
	client, version, cleanup, err := OpenWeaviate(context.Background(), weaviateTestConfig(t, server, grpcAddress))
	require.NoError(t, err)
	require.Equal(t, "1.37.3", version)
	require.NotNil(t, client)
	require.NotNil(t, cleanup)
	t.Cleanup(cleanup)
	require.True(t, reflect.ValueOf(client).Elem().FieldByName("grpcClient").IsNil(),
		"the SDK must not construct an internal gRPC client")
	require.Zero(t, closed.Load(), "successful open must transfer the live transport to its caller")

	_, err = client.GraphQL().Raw().WithQuery("{ __typename }").Do(context.Background())
	require.NoError(t, err)
	_, err = client.Batch().ObjectsBatcher().WithObjects(&models.Object{Class: "Probe"}).Do(context.Background())
	require.NoError(t, err)
	cleanup()
	require.Eventually(t, func() bool { return closed.Load() > 0 }, time.Second, time.Millisecond,
		"cleanup must close the idle HTTP connection")
}

func TestTestWeaviateConnectionClosesSuccessfulClient(t *testing.T) {
	var closed atomic.Int32
	server := startWeaviateHTTPServer(t, http.StatusOK, http.StatusOK, &closed)
	grpcAddress := startWeaviateHealthServer(t, true)
	version, err := testWeaviateConnection(context.Background(), weaviateTestConfig(t, server, grpcAddress))
	require.NoError(t, err)
	require.Equal(t, "1.37.3", version)
	require.Eventually(t, func() bool { return closed.Load() > 0 }, time.Second, time.Millisecond,
		"connection test must close its HTTP transport before returning")
}

func TestOpenWeaviateRejectsInvalidSchemeBeforeCreatingClient(t *testing.T) {
	client, version, cleanup, err := OpenWeaviate(context.Background(), types.ConnectionConfig{Scheme: "ftp"})
	require.Error(t, err)
	require.Nil(t, client)
	require.Empty(t, version)
	require.Nil(t, cleanup)
}
