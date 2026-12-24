package handler

import (
	"context"
	"errors"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

func TestDisablingMultimodalPreservesStorageBinding(t *testing.T) {
	backendID := "storage-instance"
	kb := &types.KnowledgeBase{
		StorageBackendID:      &backendID,
		StorageProviderConfig: &types.StorageProviderConfig{Provider: "s3"},
		VLMConfig:             types.VLMConfig{Enabled: true, ModelID: "vision"},
	}
	h := &InitializationHandler{}
	h.applyKnowledgeBaseInitialization(kb, &InitializationRequest{}, nil)

	require.False(t, kb.VLMConfig.IsEnabled())
	require.Empty(t, kb.VLMConfig.ModelID)
	require.Equal(t, backendID, *kb.StorageBackendID)
	require.Equal(t, "s3", kb.GetStorageProvider())
}

type initializationStorageResolver struct {
	interfaces.StorageBackendResolver
	resolve func(string, string) (*types.StorageBackend, error)
}

func (s initializationStorageResolver) ResolveBackend(_ context.Context, _ *types.Tenant, id, provider string) (*types.StorageBackend, error) {
	return s.resolve(id, provider)
}

type initializationKnowledge struct {
	interfaces.KnowledgeService
	result *types.PageResult
	err    error
}

func (s initializationKnowledge) ListPagedKnowledgeByKnowledgeBaseID(context.Context, string, *types.Pagination, types.KnowledgeListFilter) (*types.PageResult, error) {
	return s.result, s.err
}

func TestInitializationStorageChangeChecksFilesBeforeMutation(t *testing.T) {
	t.Setenv("STORAGE_ALLOW_LIST", "local,s3")
	for _, tc := range []struct {
		name      string
		result    *types.PageResult
		err       error
		wantError bool
	}{
		{name: "已有文件", result: &types.PageResult{Total: 1}, wantError: true},
		{name: "查询失败", err: errors.New("lookup failed"), wantError: true},
		{name: "查询无结果", wantError: true},
		{name: "空库允许绑定", result: &types.PageResult{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oldID := "original"
			kb := &types.KnowledgeBase{StorageBackendID: &oldID, StorageProviderConfig: &types.StorageProviderConfig{Provider: "local"}}
			h := &InitializationHandler{
				storageResolver: initializationStorageResolver{resolve: func(id, provider string) (*types.StorageBackend, error) {
					require.Equal(t, "selected", id)
					return &types.StorageBackend{ID: id, Provider: "s3"}, nil
				}},
				knowledgeService: initializationKnowledge{result: tc.result, err: tc.err},
			}
			err := h.applyKBStorageBinding(context.Background(), kb, "kb", &KBModelConfigRequest{StorageBackendID: "selected"})
			if tc.wantError {
				require.Error(t, err)
				require.Equal(t, "original", *kb.StorageBackendID)
				require.Equal(t, "local", kb.GetStorageProvider())
			} else {
				require.NoError(t, err)
				require.Equal(t, "selected", *kb.StorageBackendID)
				require.Equal(t, "s3", kb.GetStorageProvider())
			}
		})
	}
}

func TestInitializationProviderOnlyChecksTheBoundInstance(t *testing.T) {
	t.Setenv("STORAGE_ALLOW_LIST", "local,s3")
	id := "bound-instance"
	kb := &types.KnowledgeBase{StorageBackendID: &id, StorageProviderConfig: &types.StorageProviderConfig{Provider: "local"}}
	h := &InitializationHandler{storageResolver: initializationStorageResolver{resolve: func(gotID, provider string) (*types.StorageBackend, error) {
		require.Equal(t, id, gotID)
		require.Equal(t, "s3", provider)
		return nil, errors.New("provider mismatch")
	}}}
	err := h.applyKBStorageBinding(context.Background(), kb, "kb", &KBModelConfigRequest{StorageProvider: "s3"})
	require.Error(t, err)
	require.Equal(t, id, *kb.StorageBackendID)
	require.Equal(t, "local", kb.GetStorageProvider())
}

func TestInitializationProviderCannotBindAnImplicitDefault(t *testing.T) {
	h := &InitializationHandler{storageResolver: initializationStorageResolver{}}
	kb := &types.KnowledgeBase{}
	err := h.applyKBStorageBinding(context.Background(), kb, "kb", &KBModelConfigRequest{StorageProvider: "local"})
	require.Error(t, err)
	require.Nil(t, kb.StorageBackendID)
}
