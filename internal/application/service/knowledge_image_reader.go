package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	secutils "github.com/somnifex/wekbgo/internal/utils"
)

// maxRerankImageBytes caps one image read for reranking, so a mislabelled
// file cannot exhaust memory on the request path.
const maxRerankImageBytes = 32 << 20

// knowledgeImageReader 通过资源登记或知识库绑定选择图片所属的具体实例。
type knowledgeImageReader struct {
	tenantRepo      interfaces.TenantRepository
	storageResolver interfaces.StorageBackendResolver
	resourceCatalog interfaces.ResourceCatalog
}

// fileService 仅在文件路径没有指定实例时加载知识库。
func (r knowledgeImageReader) fileService(
	ctx context.Context, tenantID uint64, kb func() *types.KnowledgeBase, imageURL string,
) (interfaces.FileService, error) {
	storage := knowledgeStorage{tenantRepo: r.tenantRepo, resolver: r.storageResolver, catalog: r.resourceCatalog}
	if _, resource := types.ParseResourcePath(imageURL); resource {
		return storage.forPath(ctx, nil, imageURL)
	}
	if backendID, _, scoped := types.ParseStorageBackendPath(imageURL); scoped {
		return storage.resolve(ctx, tenantID, backendID, types.ParseProviderScheme(imageURL))
	}
	if kb == nil {
		return nil, fmt.Errorf("图片未指定存储实例，且知识库不可用")
	}
	owner := kb()
	if owner == nil || owner.TenantID != tenantID {
		return nil, fmt.Errorf("图片所属知识库不可用")
	}
	return storage.forPath(ctx, owner, imageURL)
}

// isStoredImageURL reports a URL a FileService reads: a resource:// reference
// or a provider:// URL. Such a URL must never reach the HTTP downloader,
// which is what caused issue #1282.
func isStoredImageURL(imageURL string) bool {
	_, isResourceRef := types.ParseResourcePath(imageURL)
	return isResourceRef || types.ParseProviderScheme(imageURL) != ""
}

// readStored reads a stored image. maxBytes, when positive, refuses a larger
// one instead of reading it whole.
func (r knowledgeImageReader) readStored(
	ctx context.Context, tenantID uint64, kb func() *types.KnowledgeBase, imageURL string, maxBytes int64,
) ([]byte, error) {
	fileSvc, err := r.fileService(ctx, tenantID, kb, imageURL)
	if err != nil {
		return nil, err
	}
	reader, err := fileSvc.GetFile(ctx, imageURL)
	if err != nil {
		return nil, fmt.Errorf("file service get %s: %w", imageURL, err)
	}
	defer func() { _ = reader.Close() }()
	var src io.Reader = reader
	if maxBytes > 0 {
		src = io.LimitReader(reader, maxBytes+1)
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", imageURL, err)
	}
	if maxBytes > 0 && int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("image %s is larger than %d bytes", imageURL, maxBytes)
	}
	return data, nil
}

func (s *knowledgeBaseService) imageReader() knowledgeImageReader {
	return knowledgeImageReader{
		tenantRepo:      s.tenantRepo,
		storageResolver: s.storageResolver,
		resourceCatalog: s.resourceCatalog,
	}
}

// ReadChunkImage reads the image a search result shows: the first image of
// its image_info, from the storage of the knowledge base that holds it. The
// result must come from a search the caller was authorized to run.
func (s *knowledgeBaseService) ReadChunkImage(ctx context.Context, result *types.SearchResult) ([]byte, error) {
	if result == nil {
		return nil, errors.New("no search result")
	}
	var infos []types.ImageInfo
	if err := json.Unmarshal([]byte(result.ImageInfo), &infos); err != nil || len(infos) == 0 {
		return nil, fmt.Errorf("chunk %s carries no image", result.ID)
	}
	imageURL := strings.TrimSpace(infos[0].URL)
	if imageURL == "" {
		imageURL = strings.TrimSpace(infos[0].OriginalURL)
	}
	if imageURL == "" {
		return nil, fmt.Errorf("chunk %s carries no image URL", result.ID)
	}
	if !isStoredImageURL(imageURL) {
		data, err := secutils.DownloadBytes(ctx, imageURL)
		if err != nil {
			return nil, fmt.Errorf("download %s: %w", imageURL, err)
		}
		if len(data) > maxRerankImageBytes {
			return nil, fmt.Errorf("image %s is larger than %d bytes", imageURL, maxRerankImageBytes)
		}
		return data, nil
	}
	kb, err := s.repo.GetKnowledgeBaseByID(ctx, result.KnowledgeBaseID)
	if err != nil || kb == nil {
		return nil, fmt.Errorf("knowledge base %s of chunk %s: %w", result.KnowledgeBaseID, result.ID, err)
	}
	return s.imageReader().readStored(ctx, kb.TenantID, func() *types.KnowledgeBase { return kb }, imageURL,
		maxRerankImageBytes)
}
