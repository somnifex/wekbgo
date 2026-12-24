package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/models/embedding"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type kbDeleteKnowledgeRepository struct {
	interfaces.KnowledgeRepository
	rows      []*types.Knowledge
	deleteErr error
	commits   int
	events    *[]string
}

func (r *kbDeleteKnowledgeRepository) ListKnowledgeByKnowledgeBaseID(context.Context, uint64, string) ([]*types.Knowledge, error) {
	return r.rows, nil
}

func (r *kbDeleteKnowledgeRepository) DeleteKnowledgeListWithStorageAccounting(context.Context, uint64, string, []string) error {
	*r.events = append(*r.events, "database")
	if r.deleteErr != nil {
		return r.deleteErr
	}
	r.commits++
	r.rows = nil
	return nil
}

type kbDeleteChunkRepository struct {
	interfaces.ChunkRepository
	listErr   error
	deleteErr error
	events    *[]string
}

func (r *kbDeleteChunkRepository) ListImageInfoByKnowledgeIDs(context.Context, uint64, []string) ([]interfaces.ChunkImageInfo, error) {
	return nil, r.listErr
}

func (r *kbDeleteChunkRepository) DeleteChunksByKnowledgeID(context.Context, uint64, string) error {
	*r.events = append(*r.events, "chunks")
	return r.deleteErr
}

type kbDeleteModelService struct {
	interfaces.ModelService
	err error
}
type kbDeleteEmbedder struct{ embedding.Embedder }

func (kbDeleteEmbedder) GetDimensions() int { return 16 }
func (s *kbDeleteModelService) GetEmbeddingModel(context.Context, string) (embedding.Embedder, error) {
	return kbDeleteEmbedder{}, s.err
}

type kbDeleteRetrieveEngine struct {
	interfaces.RetrieveEngineService
	err    error
	events *[]string
}

func (*kbDeleteRetrieveEngine) EngineType() types.RetrieverEngineType {
	return types.PostgresRetrieverEngineType
}
func (*kbDeleteRetrieveEngine) Support() []types.RetrieverType {
	return []types.RetrieverType{types.VectorRetrieverType}
}
func (e *kbDeleteRetrieveEngine) DeleteByKnowledgeIDList(context.Context, []string, int, string) error {
	*e.events = append(*e.events, "index")
	return e.err
}

type kbDeleteRetrieveRegistry struct {
	interfaces.RetrieveEngineRegistry
	engine *kbDeleteRetrieveEngine
}

func (r *kbDeleteRetrieveRegistry) GetOrLoadByStoreID(context.Context, uint64, string) (interfaces.RetrieveEngineService, error) {
	return r.engine, nil
}

type kbDeleteStoreOwnership struct{}

func (kbDeleteStoreOwnership) StoreOwnedBy(context.Context, string, uint64) (bool, error) {
	return true, nil
}

type kbDeleteGraph struct {
	interfaces.RetrieveGraphRepository
	err    error
	events *[]string
}

func (g *kbDeleteGraph) DelGraph(context.Context, []types.NameSpace) error {
	*g.events = append(*g.events, "graph")
	return g.err
}

type kbDeleteFileService struct {
	interfaces.FileService
	err    error
	events *[]string
}

func (f *kbDeleteFileService) DeleteFile(context.Context, string) error {
	*f.events = append(*f.events, "file")
	return f.err
}

type kbDeleteCatalog struct {
	interfaces.ResourceCatalog
	listErr error
}

func (c *kbDeleteCatalog) ListReferencesByOwner(context.Context, string, ...string) ([]string, error) {
	return nil, c.listErr
}

func kbDeleteWorker(t *testing.T) (*knowledgeBaseService, *asynq.Task, *[]string) {
	t.Helper()
	events := &[]string{}
	repository := &kbDeleteKnowledgeRepository{rows: []*types.Knowledge{
		{ID: "k1", KnowledgeBaseID: "kb", TenantID: 7, EmbeddingModelID: "model", FilePath: "local://7/kb/source.pdf", StorageSize: 30},
	}, events: events}
	engine := &kbDeleteRetrieveEngine{events: events}
	worker := &knowledgeBaseService{
		kgRepo:          repository,
		chunkRepo:       &kbDeleteChunkRepository{events: events},
		modelService:    &kbDeleteModelService{},
		retrieveEngine:  &kbDeleteRetrieveRegistry{engine: engine},
		ownership:       kbDeleteStoreOwnership{},
		tenantRepo:      &knowledgeStorageTenantRepository{knowledgeStorageTenantLookup: knowledgeStorageTenantLookup{tenant: &types.Tenant{ID: 7}}},
		storageResolver: &knowledgeStorageResolver{services: map[string]interfaces.FileService{"storage-1": &kbDeleteFileService{events: events}}},
		graphEngine:     &kbDeleteGraph{events: events},
	}
	vector := "vector-1"
	payload, err := json.Marshal(types.KBDeletePayload{TenantID: 7, KnowledgeBaseID: "kb", StorageBackendID: "storage-1", StorageProvider: "local", VectorStoreID: &vector})
	require.NoError(t, err)
	return worker, asynq.NewTask(types.TypeKBDelete, payload), events
}

func TestKBDeleteWorkerStopsAtFailedCleanupStage(t *testing.T) {
	for _, stage := range []string{"image-list", "catalog-list", "model", "index", "file", "chunks", "graph", "database"} {
		t.Run(stage, func(t *testing.T) {
			worker, task, events := kbDeleteWorker(t)
			wantErr := errors.New("临时清理失败")
			expected := []string{}
			switch stage {
			case "image-list":
				worker.chunkRepo.(*kbDeleteChunkRepository).listErr = wantErr
			case "catalog-list":
				worker.resourceCatalog = &kbDeleteCatalog{listErr: wantErr}
			case "model":
				worker.modelService.(*kbDeleteModelService).err = wantErr
			case "index":
				worker.retrieveEngine.(*kbDeleteRetrieveRegistry).engine.err = wantErr
				expected = []string{"index"}
			case "file":
				worker.storageResolver.(*knowledgeStorageResolver).services["storage-1"].(*kbDeleteFileService).err = wantErr
				expected = []string{"index", "file"}
			case "chunks":
				worker.chunkRepo.(*kbDeleteChunkRepository).deleteErr = wantErr
				expected = []string{"index", "file", "chunks"}
			case "graph":
				worker.graphEngine.(*kbDeleteGraph).err = wantErr
				expected = []string{"index", "file", "chunks", "graph"}
			case "database":
				worker.kgRepo.(*kbDeleteKnowledgeRepository).deleteErr = wantErr
				expected = []string{"index", "file", "chunks", "graph", "database"}
			}
			require.ErrorIs(t, worker.ProcessKBDelete(context.Background(), task), wantErr)
			require.Equal(t, expected, *events)
			require.Zero(t, worker.kgRepo.(*kbDeleteKnowledgeRepository).commits)
			require.Len(t, worker.kgRepo.(*kbDeleteKnowledgeRepository).rows, 1)
		})
	}
}

func TestKBDeleteWorkerRetriesDatabaseFailureAndThenBecomesNoOp(t *testing.T) {
	worker, task, events := kbDeleteWorker(t)
	repository := worker.kgRepo.(*kbDeleteKnowledgeRepository)
	repository.deleteErr = errors.New("知识删除事务失败")
	require.Error(t, worker.ProcessKBDelete(context.Background(), task))
	require.Zero(t, repository.commits)
	repository.deleteErr = nil
	require.NoError(t, worker.ProcessKBDelete(context.Background(), task))
	require.Equal(t, 1, repository.commits)
	before := len(*events)
	require.NoError(t, worker.ProcessKBDelete(context.Background(), task))
	require.Len(t, *events, before)
	require.Equal(t, 1, repository.commits)
}

func TestKBDeleteWorkerCleansDraftWithoutVectorDependencies(t *testing.T) {
	worker, task, events := kbDeleteWorker(t)
	worker.kgRepo.(*kbDeleteKnowledgeRepository).rows[0].EmbeddingModelID = ""
	worker.retrieveEngine = nil
	worker.modelService = nil
	worker.ownership = nil
	require.NoError(t, worker.ProcessKBDelete(context.Background(), task))
	require.Equal(t, []string{"file", "chunks", "graph", "database"}, *events)
}

type kbDeleteBaseRepository struct {
	interfaces.KnowledgeBaseRepository
	kb *types.KnowledgeBase
}

func (r *kbDeleteBaseRepository) GetKnowledgeBaseByID(context.Context, string) (*types.KnowledgeBase, error) {
	return r.kb, nil
}
func (r *kbDeleteBaseRepository) DeleteKnowledgeBase(context.Context, string) error {
	*r.kb.VectorStoreID = "changed-vector"
	*r.kb.StorageBackendID = "changed-storage"
	r.kb.SetStorageProvider("s3")
	return nil
}

type kbDeleteQueue struct{ task *asynq.Task }

func (q *kbDeleteQueue) Enqueue(task *asynq.Task, _ ...asynq.Option) (*asynq.TaskInfo, error) {
	q.task = task
	return &asynq.TaskInfo{ID: "delete-task"}, nil
}

func TestKBDeleteEnqueuesIndependentStorageSnapshot(t *testing.T) {
	vector, storage := "original-vector", "original-storage"
	kb := &types.KnowledgeBase{ID: "kb", TenantID: 7, VectorStoreID: &vector, StorageBackendID: &storage}
	kb.SetStorageProvider("local")
	queue := &kbDeleteQueue{}
	service := &knowledgeBaseService{repo: &kbDeleteBaseRepository{kb: kb}, asynqClient: queue}
	ctx := context.WithValue(context.Background(), types.TenantIDContextKey, uint64(7))
	ctx = context.WithValue(ctx, types.TenantInfoContextKey, &types.Tenant{ID: 7})
	require.NoError(t, service.DeleteKnowledgeBase(ctx, "kb"))
	require.NotNil(t, queue.task)
	var payload types.KBDeletePayload
	require.NoError(t, json.Unmarshal(queue.task.Payload(), &payload))
	require.Equal(t, uint64(7), payload.TenantID)
	require.Equal(t, "kb", payload.KnowledgeBaseID)
	require.Equal(t, "original-vector", *payload.VectorStoreID)
	require.Equal(t, "original-storage", payload.StorageBackendID)
	require.Equal(t, "local", payload.StorageProvider)
}
