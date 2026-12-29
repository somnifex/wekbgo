package service

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/somnifex/wekbgo/internal/datasource"
	"github.com/somnifex/wekbgo/internal/datasource/remotefile"
	"github.com/somnifex/wekbgo/internal/types"
)

const sourceScope = "remote_scope"

func bindSource(ds *types.DataSource, cfg *types.DataSourceConfig) error {
	ds.SyncDeletions = false
	ds.LastSyncCursor = nil
	ds.LastSyncResult = nil
	ds.LastSyncAt = nil
	scope, _, _, err := remotefile.Identity(ds.Type, cfg)
	if err != nil {
		return err
	}
	if cfg.Settings == nil {
		cfg.Settings = map[string]any{}
	}
	cfg.Settings[sourceScope] = scope
	return remoteSettings(cfg)
}

func remoteSettings(cfg *types.DataSourceConfig) error {
	for k := range cfg.Settings {
		switch k {
		case sourceScope, "include_extensions", "exclude_extensions", "exclude_directories", "recursive", "skip_hidden":
		default:
			return datasource.ErrInvalidConfig
		}
	}
	return nil
}

func storageHost(raw string) string {
	if raw == "" {
		return "aws"
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	h := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if strings.HasSuffix(h, ".amazonaws.com") || strings.HasSuffix(h, ".amazonaws.com.cn") {
		return "aws"
	}
	return h
}

// Read only the bound location. Resolving a file service here could create a bucket.
func (s *DataSourceService) checkFileSource(ctx context.Context, ds *types.DataSource, cfg *types.DataSourceConfig) error {
	if !types.IsRemoteFileSource(ds.Type) {
		return nil
	}
	if cfg == nil {
		return datasource.ErrInvalidConfig
	}
	if err := remoteSettings(cfg); err != nil {
		return err
	}
	scope, endpoint, bucket, err := remotefile.Identity(ds.Type, cfg)
	if err != nil {
		return err
	}
	if cfg.Settings[sourceScope] != scope {
		return errors.New("source location changed; create a new data source")
	}
	if ds.Type != types.ConnectorTypeS3Source {
		return nil
	}
	kb, err := s.kbService.GetKnowledgeBaseByID(ctx, ds.KnowledgeBaseID)
	if err != nil || kb == nil || storageBackendID(kb.StorageBackendID) == "" || s.storage == nil {
		return errors.New("knowledge base storage binding unavailable")
	}
	target, err := s.storage.ResolveBackend(ctx, storageBackendID(kb.StorageBackendID), kb.GetStorageProvider())
	if err != nil || target == nil {
		return errors.New("knowledge base storage unavailable")
	}
	if target.Provider != "local" && (bucket == target.Config.BucketName || bucket == target.Config.TempBucketName) && storageHost(endpoint) == storageHost(target.Config.Endpoint) {
		return errors.New("source and knowledge base must use separate buckets")
	}
	return nil
}
