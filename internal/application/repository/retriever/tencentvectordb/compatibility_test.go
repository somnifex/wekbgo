package tencentvectordb

import (
	"context"
	"maps"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"github.com/tencent/vectordatabase-sdk-go/tcvectordb"
	"github.com/tencent/vectordatabase-sdk-go/tcvectordb/olama"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestTencentVectorDBCollectionIsolation(t *testing.T) {
	repo := &repository{collectionBaseName: "docs", useDimensionSuffix: true}
	require.True(t, repo.matchesCollection("docs_512"))
	require.False(t, repo.matchesCollection("docs_private_512"))
	indexes := tcvectordb.Indexes{VectorIndex: []tcvectordb.VectorIndex{{FilterIndex: tcvectordb.FilterIndex{FieldName: fieldVector}, Dimension: 512, MetricType: tcvectordb.COSINE}}, SparseVectorIndex: []tcvectordb.SparseVectorIndex{{FieldName: fieldSparseVector, MetricType: tcvectordb.IP}}}
	require.ErrorContains(t, validateIndexes(indexes, 384), "384-dimensional")
	require.ErrorContains(t, validateIndexes(indexes, 512), fieldKnowledgeBaseID)
}

// Exercise the SDK's wire requests without requiring a cloud account.
type collectionServer struct {
	olama.UnimplementedSearchEngineServer
	mu      sync.Mutex
	created map[string]*olama.CreateCollectionRequest
}

func (*collectionServer) ListDatabases(context.Context, *olama.DatabaseRequest) (*olama.DatabaseResponse, error) {
	return &olama.DatabaseResponse{Databases: []string{"north", "south", "restricted"}, Info: map[string]*olama.DatabaseItem{
		"north": {}, "south": {}, "restricted": {},
	}}, nil
}

func (s *collectionServer) DescribeCollection(_ context.Context, req *olama.DescribeCollectionRequest) (*olama.DescribeCollectionResponse, error) {
	if req.Database == "restricted" {
		return nil, status.Error(codes.PermissionDenied, "access denied")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.created[req.Database]; c != nil {
		return &olama.DescribeCollectionResponse{Collection: c}, nil
	}
	return &olama.DescribeCollectionResponse{Code: int32(tcvectordb.ERR_UNDEFINED_COLLECTION)}, nil
}

func (s *collectionServer) CreateCollection(_ context.Context, req *olama.CreateCollectionRequest) (*olama.CreateCollectionResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created[req.Database] = req
	return &olama.CreateCollectionResponse{}, nil
}

func TestTencentVectorDBDatabaseScope(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	backend := &collectionServer{created: make(map[string]*olama.CreateCollectionRequest)}
	var mu sync.Mutex
	var calls []string
	server := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		mu.Lock()
		calls = append(calls, info.FullMethod)
		mu.Unlock()
		return next(ctx, req)
	}))
	olama.RegisterSearchEngineServer(server, backend)
	go server.Serve(listener)
	t.Cleanup(server.Stop)
	client, err := tcvectordb.NewRpcClient(listener.Addr().String(), "fixture", "test", &tcvectordb.ClientOption{Timeout: 3 * time.Second})
	require.NoError(t, err)
	t.Cleanup(client.Close)
	ensure := func(database string, replicas int) error {
		cfg := &types.IndexConfig{CollectionName: "docs", ReplicaNumber: replicas}
		r := NewTencentVectorDBRetrieveEngineRepository(client, database, cfg).(*repository)
		return r.ensureCollection(t.Context(), 512)
	}
	require.NoError(t, ensure("north", 2))
	require.NoError(t, ensure("south", 3))
	require.NoError(t, ensure("north", 2))
	backend.mu.Lock()
	created := maps.Clone(backend.created)
	backend.mu.Unlock()
	for db, replicas := range map[string]uint32{"north": 2, "south": 3} {
		req := created[db]
		require.NotNil(t, req)
		require.Equal(t, "docs", req.Collection)
		require.Equal(t, replicas, req.ReplicaNum)
	}
	mu.Lock()
	calls = nil
	mu.Unlock()
	require.ErrorContains(t, ensure("restricted", 2), "access denied")
	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, []string{"/olama.SearchEngine/listDatabases", "/olama.SearchEngine/describeCollection"}, calls)
}
