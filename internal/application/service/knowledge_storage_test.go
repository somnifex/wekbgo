package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	filesvc "github.com/somnifex/wekbgo/internal/application/service/file"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type knowledgeStorageResolver struct {
	services    map[string]interfaces.FileService
	err         error
	seenBackend string
}

func (r *knowledgeStorageResolver) ResolveFileService(_ context.Context, id, _, _ string) (interfaces.FileService, string, error) {
	r.seenBackend = id
	if r.err != nil {
		return nil, "", r.err
	}
	svc := r.services[id]
	if svc == nil {
		return nil, "", errors.New("instance missing")
	}
	return svc, id, nil
}
func (r *knowledgeStorageResolver) ResolveBackend(context.Context, string, string) (*types.StorageBackend, error) {
	return nil, nil
}

type knowledgeStorageCatalog struct {
	interfaces.ResourceCatalog
	resource *types.StoredResource
	err      error
	calls    int
}

func (c *knowledgeStorageCatalog) Resolve(context.Context, string) (*types.StoredResource, error) {
	c.calls++
	return c.resource, c.err
}

func TestKnowledgeStorageUsesKnowledgeBaseInstance(t *testing.T) {
	ctx := context.Background()
	svc := filesvc.NewBackendScopedFileService("kb-instance", filesvc.NewLocalFileService(t.TempDir(), ""))
	resolver := &knowledgeStorageResolver{services: map[string]interfaces.FileService{"kb-instance": svc}}
	kb := &types.KnowledgeBase{StorageBackendID: ptrStorageBackendID("kb-instance")}
	got, err := (knowledgeStorage{resolver: resolver}).forKB(ctx, kb)
	require.NoError(t, err)
	_, err = got.SaveBytes(ctx, []byte("from-kb"), "source.txt", false)
	require.NoError(t, err)
	require.Equal(t, "kb-instance", resolver.seenBackend)
}

func TestKnowledgeStorageRejectsImplicitDefaultAndConflictingBinding(t *testing.T) {
	ctx := context.Background()
	defaultSvc := filesvc.NewLocalFileService(t.TempDir(), "")
	resolver := &knowledgeStorageResolver{services: map[string]interfaces.FileService{"": defaultSvc, "bound": defaultSvc}}
	catalog := &knowledgeStorageCatalog{resource: &types.StoredResource{
		StorageBackendID: "bound", Provider: "local", PhysicalPath: "storage://other/local://7/kb/example.png",
	}}
	storage := knowledgeStorage{resolver: resolver, catalog: catalog}
	kb := &types.KnowledgeBase{}
	_, err := storage.forKB(ctx, kb)
	require.ErrorContains(t, err, "未绑定存储实例")
	_, err = storage.forPath(ctx, kb, "local://7/kb/example.png")
	require.ErrorContains(t, err, "未绑定存储实例")
	_, err = storage.forPath(ctx, kb, "resource://abcdefghijklmnopqrstuv")
	require.ErrorContains(t, err, "登记实例不一致")
	kb.StorageBackendID = ptrStorageBackendID("bound")
	_, err = storage.forPath(ctx, kb, "local://7/kb/example.png")
	require.NoError(t, err)
	require.Equal(t, "bound", resolver.seenBackend)
}

func TestKnowledgeStorageResourceUsesRegisteredOwnerAndInstance(t *testing.T) {
	ctx := context.Background()
	svc := filesvc.NewBackendScopedFileService("resource-instance", filesvc.NewLocalFileService(t.TempDir(), ""))
	resolver := &knowledgeStorageResolver{services: map[string]interfaces.FileService{"resource-instance": svc}}
	catalog := &knowledgeStorageCatalog{resource: &types.StoredResource{StorageBackendID: "resource-instance", Provider: "local", PhysicalPath: "local://7/kb/example.png"}}
	kb := &types.KnowledgeBase{StorageBackendID: ptrStorageBackendID("other-instance")}
	got, err := (knowledgeStorage{resolver: resolver, catalog: catalog}).forPath(ctx, kb, "resource://abcdefghijklmnopqrstuv")
	require.NoError(t, err)
	_, err = got.SaveBytes(ctx, []byte("resource-owner"), "image.bin", false)
	require.NoError(t, err)
	require.Equal(t, "resource-instance", resolver.seenBackend)
	require.Equal(t, 1, catalog.calls)
}
func TestKnowledgeStorageFailsClosedForMissingBindingAndResolverFailure(t *testing.T) {
	ctx := context.Background()
	kb := &types.KnowledgeBase{StorageBackendID: ptrStorageBackendID("bound")}
	_, err := (knowledgeStorage{resolver: &knowledgeStorageResolver{err: errors.New("offline")}}).forKB(ctx, kb)
	require.ErrorContains(t, err, "offline")
	resolver := &knowledgeStorageResolver{services: map[string]interfaces.FileService{}}
	catalog := &knowledgeStorageCatalog{resource: &types.StoredResource{Provider: "local"}}
	_, err = (knowledgeStorage{resolver: resolver, catalog: catalog}).forPath(ctx, kb, "resource://abcdefghijklmnopqrstuv")
	require.ErrorContains(t, err, "未绑定存储实例")
	require.Empty(t, resolver.seenBackend)
	_, err = (knowledgeStorage{resolver: resolver}).forKB(ctx, &types.KnowledgeBase{})
	require.Error(t, err)
}

func TestKBDeleteFilesUseSnapshottedInstance(t *testing.T) {
	ctx := context.Background()
	rootA, rootB := t.TempDir(), t.TempDir()
	path := "local://7/kb/source.pdf"
	for _, root := range []string{rootA, rootB} {
		full := filepath.Join(root, "7", "kb", "source.pdf")
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte("same path"), 0o600))
	}
	svcA := filesvc.NewBackendScopedFileService("instance-a", filesvc.NewLocalFileService(rootA, ""))
	svcB := filesvc.NewBackendScopedFileService("instance-b", filesvc.NewLocalFileService(rootB, ""))
	s := &knowledgeBaseService{

		storageResolver: &knowledgeStorageResolver{services: map[string]interfaces.FileService{"instance-a": svcA, "instance-b": svcB}},
	}
	files, err := s.storage().resolveKBDeleteFiles(ctx, types.KBDeletePayload{KnowledgeBaseID: "kb", StorageBackendID: "instance-a", StorageProvider: "local"}, []*types.Knowledge{{ID: "k1", KnowledgeBaseID: "kb", FilePath: path}}, nil)
	require.NoError(t, err)
	require.NoError(t, s.storage().deleteKBDeleteFiles(ctx, []string{"k1"}, files))
	_, err = os.Stat(filepath.Join(rootA, "7", "kb", "source.pdf"))
	require.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(rootB, "7", "kb", "source.pdf"))
	require.NoError(t, err)
}

func TestKBDeleteFilesFailBeforeCleanupWhenSnapshotMissing(t *testing.T) {
	_, err := (&knowledgeBaseService{}).storage().resolveKBDeleteFiles(context.Background(), types.KBDeletePayload{KnowledgeBaseID: "kb"}, []*types.Knowledge{{ID: "k1", KnowledgeBaseID: "kb", FilePath: "local://7/kb/source.pdf"}}, nil)
	require.ErrorContains(t, err, "缺少知识库存储实例快照")
}

type sharedResourceReleaseCatalog struct {
	interfaces.ResourceCatalog
	remaining int64
	releases  int
}

func (c *sharedResourceReleaseCatalog) Release(context.Context, string, string, string) (int64, error) {
	c.releases++
	return c.remaining, nil
}

func (c *sharedResourceReleaseCatalog) DeleteForOwners(_ context.Context, _, _ string, _ []string, deleteFile func(string) error) error {
	c.releases++
	if c.remaining > 0 {
		return nil
	}
	return deleteFile("local://7/kb/image.png")
}

type deleteTrackingFileService struct {
	interfaces.FileService
	deleted []string
	err     error
}

func (s *deleteTrackingFileService) DeleteFile(_ context.Context, path string) error {
	s.deleted = append(s.deleted, path)
	return s.err
}

func TestKBDeleteKeepsResourceClaimedByAnotherOwner(t *testing.T) {
	catalog := &sharedResourceReleaseCatalog{remaining: 1}
	fileService := &deleteTrackingFileService{}
	service := &knowledgeBaseService{resourceCatalog: catalog}
	require.NoError(t, service.storage().deleteKBDeleteFiles(context.Background(), []string{"knowledge-being-deleted"}, map[string]interfaces.FileService{
		"resource://abcdefghijklmnopqrstuv": fileService,
	}))
	require.Equal(t, 1, catalog.releases)
	require.Empty(t, fileService.deleted)
}

func TestKBDeleteFileFailureIsRetryable(t *testing.T) {
	wantErr := errors.New("object store unavailable")
	fileService := &deleteTrackingFileService{err: wantErr}
	service := &knowledgeBaseService{}
	err := service.storage().deleteKBDeleteFiles(context.Background(), []string{"knowledge-1"}, map[string]interfaces.FileService{
		"local://7/kb/source.pdf": fileService,
	})
	require.ErrorIs(t, err, wantErr)
}

func TestKBDeleteFilesCanRetryAfterResourceWasDeleted(t *testing.T) {
	catalog := &knowledgeStorageCatalog{err: types.ErrStoredResourceNotFound}
	service := &knowledgeBaseService{resourceCatalog: catalog}
	const ref = "resource://abcdefghijklmnopqrstuv"
	files, err := service.storage().resolveKBDeleteFiles(context.Background(), types.KBDeletePayload{KnowledgeBaseID: "kb"}, []*types.Knowledge{
		{ID: "k1", KnowledgeBaseID: "kb", FilePath: ref},
	}, nil)
	require.NoError(t, err)
	require.Contains(t, files, ref)
	require.Nil(t, files[ref])
	require.NoError(t, service.storage().deleteKBDeleteFiles(context.Background(), []string{"k1"}, files))
}

func TestKBDeleteFilesRejectIncompleteResourceBeforeStorage(t *testing.T) {
	catalog := &knowledgeStorageCatalog{resource: &types.StoredResource{StorageBackendID: "other"}}
	resolver := &knowledgeStorageResolver{}
	service := &knowledgeBaseService{resourceCatalog: catalog, storageResolver: resolver}
	_, err := service.storage().resolveKBDeleteFiles(context.Background(), types.KBDeletePayload{KnowledgeBaseID: "kb"}, []*types.Knowledge{
		{ID: "k1", KnowledgeBaseID: "kb", FilePath: "resource://abcdefghijklmnopqrstuv"},
	}, nil)
	require.ErrorContains(t, err, "存储绑定不完整")
	require.Empty(t, resolver.seenBackend)
}

func TestKBDeleteFilesRejectMismatchedKBBeforeStorage(t *testing.T) {
	resolver := &knowledgeStorageResolver{}
	service := &knowledgeBaseService{storageResolver: resolver}
	_, err := service.storage().resolveKBDeleteFiles(context.Background(), types.KBDeletePayload{KnowledgeBaseID: "kb", StorageBackendID: "storage-7"}, []*types.Knowledge{
		{ID: "k1", KnowledgeBaseID: "different", FilePath: "local://99/other/source.pdf"},
	}, nil)
	require.ErrorContains(t, err, "所属范围不一致")
	require.Empty(t, resolver.seenBackend)
}

func ptrStorageBackendID(id string) *string { return &id }

func TestCloneAndRetireScopedImages(t *testing.T) {
	ctx := t.Context()
	db := recoverySQLite(t)
	src := filesvc.NewBackendScopedFileService("history", filesvc.NewLocalFileService(t.TempDir(), ""))
	dst := filesvc.NewBackendScopedFileService("copy", filesvc.NewLocalFileService(t.TempDir(), ""))
	resolver := &knowledgeStorageResolver{services: map[string]interfaces.FileService{"history": src, "copy": dst}}
	s := knowledgeService{db: db, storageResolver: resolver}
	kb := &types.KnowledgeBase{ID: "kb", StorageBackendID: ptrStorageBackendID("other")}
	ref, err := src.SaveBytes(ctx, []byte("image bytes"), "image.png", false)
	require.NoError(t, err)
	read := func(svc interfaces.FileService, path string) {
		t.Helper()
		r, err := svc.GetFile(ctx, path)
		require.NoError(t, err)
		defer r.Close()
		b, err := io.ReadAll(r)
		require.NoError(t, err)
		require.Equal(t, "image bytes", string(b))
	}
	const external = "https://example.org/a.jpg"
	images := []types.ImageInfo{{URL: ref, OriginalURL: ref}, {URL: ref}, {URL: external}}
	for _, kind := range []string{"document", "faq"} {
		kb.Type = kind
		cache := map[string]string{}
		raw, err := json.Marshal(images)
		require.NoError(t, err)
		result, copied, err := s.cloneChunkImageInfo(ctx, kb, dst, string(raw), "new", cache, nil)
		require.NoError(t, err)
		require.Len(t, copied, 1)
		require.Equal(t, "history", resolver.seenBackend)
		read(dst, copied[0])
		var refs []types.ImageInfo
		require.NoError(t, json.Unmarshal([]byte(result), &refs))
		require.Equal(t, copied[0], refs[0].OriginalURL)
		require.Equal(t, copied[0], refs[1].URL)
		require.Equal(t, external, refs[2].URL)
		_, more, err := s.cloneChunkImageInfo(ctx, kb, dst, string(raw), "new", cache, nil)
		require.NoError(t, err)
		require.Empty(t, more)
	}
	bad, err := json.Marshal(append(images, types.ImageInfo{URL: "storage://missing/local://missing.png"}))
	require.NoError(t, err)
	_, partial, err := s.cloneChunkImageInfo(ctx, kb, dst, string(bad), "new", map[string]string{}, nil)
	require.Error(t, err)
	require.Len(t, partial, 1)
	cleanupCopiedObjects(ctx, dst, nil, partial)
	read(src, ref)
	job := retiredFile{KnowledgeID: "doc", KnowledgeBaseID: "kb", BackendID: "history", Ref: ref}
	require.NoError(t, db.Exec("UPDATE knowledges SET file_path=? WHERE id='doc'", ref).Error)
	require.NoError(t, s.releaseRetiredFile(ctx, job))
	read(src, ref)
	require.NoError(t, db.Exec("UPDATE knowledges SET file_path='' WHERE id='doc'").Error)
	info, err := json.Marshal(images)
	require.NoError(t, err)
	version := versionSnapshot{File: types.Knowledge{ID: "doc", KnowledgeBaseID: "kb"}, Chunks: []types.Chunk{{ImageInfo: string(info)}}}
	archive, err := version.compress()
	require.NoError(t, err)
	require.NoError(t, db.Exec(`INSERT INTO knowledge_versions(knowledge_id,version_number,knowledge_base_id,file_name,file_size,file_path,snapshot) VALUES('doc',1,'kb','old',1,'old',?)`, archive).Error)
	require.NoError(t, retainVersionResources(ctx, db, "doc", 1, version.Chunks))
	target := &types.KnowledgeBase{ID: "elsewhere", StorageBackendID: ptrStorageBackendID("copy")}
	require.ErrorContains(t, s.checkVersionStorage(ctx, kb, target, []string{"doc"}), "历史文件需要先迁移存储")
	read(src, ref)
	require.NoError(t, s.releaseRetiredFile(ctx, job))
	read(src, ref)
	require.NoError(t, db.Exec("DELETE FROM knowledge_versions WHERE knowledge_id='doc'").Error)
	delete(resolver.services, "history")
	require.Error(t, s.releaseRetiredFile(ctx, job))
	read(src, ref)
	resolver.services["history"] = src
	require.NoError(t, s.releaseRetiredFile(ctx, job))
	_, err = src.GetFile(ctx, ref)
	require.Error(t, err)
}
