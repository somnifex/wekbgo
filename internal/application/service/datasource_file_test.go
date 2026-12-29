package service

import (
	"context"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type sourceKB struct {
	interfaces.KnowledgeBaseService
}

func (sourceKB) GetKnowledgeBaseByID(context.Context, string) (*types.KnowledgeBase, error) {
	id := "storage"
	return &types.KnowledgeBase{StorageBackendID: &id}, nil
}

type sourceTarget struct {
	interfaces.StorageBackendResolver
	backend types.StorageBackend
}

func (r *sourceTarget) ResolveBackend(context.Context, string, string) (*types.StorageBackend, error) {
	return &r.backend, nil
}

func TestDataSourceS3Separation(t *testing.T) {
	target := &sourceTarget{}
	target.backend.Provider = "s3"
	target.backend.Config.Endpoint = "https://s3.us-east-1.amazonaws.com"
	target.backend.Config.BucketName = "docs"
	s := &DataSourceService{kbService: sourceKB{}, storage: target}
	ds := &types.DataSource{Type: types.ConnectorTypeS3Source, SyncDeletions: true}
	cfg := &types.DataSourceConfig{Credentials: map[string]any{"bucket": "docs", "region": "us-east-1", "access_key_id": "reader", "secret_access_key": "test", "prefix": "in"}}
	require.NoError(t, bindSource(ds, cfg))
	require.False(t, ds.SyncDeletions)
	require.ErrorContains(t, s.checkFileSource(t.Context(), ds, cfg), "separate buckets")
	target.backend.Config.BucketName = "kb"
	target.backend.Config.TempBucketName = "docs"
	require.ErrorContains(t, s.checkFileSource(t.Context(), ds, cfg), "separate buckets")
	target.backend.Config.TempBucketName = ""
	cfg.Credentials["access_key_id"] = "rotated"
	require.NoError(t, s.checkFileSource(t.Context(), ds, cfg))
	cfg.Credentials["prefix"] = "other"
	require.ErrorContains(t, s.checkFileSource(t.Context(), ds, cfg), "location changed")
}
