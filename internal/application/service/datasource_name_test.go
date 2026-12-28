package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/datasource"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type nameSyncSource struct{ datasource.Connector }

func (nameSyncSource) Type() string { return "name-test" }
func (nameSyncSource) FetchIncremental(context.Context, *types.DataSourceConfig, *types.SyncCursor) ([]types.FetchedItem, *types.SyncCursor, error) {
	return []types.FetchedItem{{URL: "https://example.org/" + strings.Repeat("a", 252) + ".txt"}, {URL: "https://example.org/ok.txt"}}, &types.SyncCursor{LastSchemaHash: "after"}, nil
}

type streamedNameSync struct{ nameSyncSource }

func (s streamedNameSync) FetchStream(ctx context.Context, cfg *types.DataSourceConfig, cur *types.SyncCursor, h datasource.StreamHandler) (*types.SyncCursor, error) {
	items, next, err := s.FetchIncremental(ctx, cfg, cur)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if err := h.Emit(ctx, item); err != nil {
			return nil, err
		}
	}
	return next, h.Checkpoint(ctx, next)
}

type nameSyncKB struct {
	interfaces.KnowledgeBaseService
}

func (nameSyncKB) GetKnowledgeBaseByID(_ context.Context, id string) (*types.KnowledgeBase, error) {
	return &types.KnowledgeBase{ID: id}, nil
}

type nameSyncSink struct {
	interfaces.KnowledgeService
	saved []string
}

func (s *nameSyncSink) CreateKnowledgeFromURL(_ context.Context, _, url, _, _ string, _ *bool, _ string, _ []string, _ string, _ *types.KnowledgeProcessOverrides) (*types.Knowledge, error) {
	name := extractFileNameFromURL(url)
	if err := validateKnowledgeNames(name); err != nil {
		return nil, err
	}
	s.saved = append(s.saved, name)
	return nil, nil
}

func TestSyncContinuesAfterLongName(t *testing.T) {
	for _, source := range []datasource.Connector{nameSyncSource{}, streamedNameSync{}} {
		s, _, _ := driveSetup(t)
		ctx := t.Context()
		sink := &nameSyncSink{}
		s.knowledgeService, s.kbService = sink, nameSyncKB{}
		require.NoError(t, s.connectorRegistry.Register(source))
		ds := &types.DataSource{ID: "source", Name: "source", KnowledgeBaseID: "kb", Type: source.Type(), SyncMode: types.SyncModeIncremental, Status: types.DataSourceStatusActive, Config: types.JSON(`{}`)}
		require.NoError(t, s.dsRepo.Create(ctx, ds))
		log := &types.SyncLog{ID: "names", DataSourceID: ds.ID, Status: types.SyncLogStatusRunning}
		require.NoError(t, s.syncLogRepo.Create(ctx, log))
		payload, err := json.Marshal(types.DataSourceSyncPayload{DataSourceID: ds.ID, SyncLogID: log.ID})
		require.NoError(t, err)
		require.NoError(t, s.ProcessSync(ctx, asynq.NewTask("sync", payload)))
		require.Equal(t, []string{"ok.txt"}, sink.saved)
		saved, err := s.dsRepo.FindByID(ctx, ds.ID)
		require.NoError(t, err)
		cursor, err := saved.ParseSyncCursor()
		require.NoError(t, err)
		require.NotNil(t, cursor)
		require.Equal(t, "after", cursor.LastSchemaHash)
		done, err := s.syncLogRepo.FindByID(ctx, log.ID)
		require.NoError(t, err)
		require.Equal(t, types.SyncLogStatusPartial, done.Status)
		require.Equal(t, 1, done.ItemsFailed)
		require.Equal(t, 1, done.ItemsCreated)
		var result types.SyncResult
		require.NoError(t, json.Unmarshal(done.Result, &result))
		require.Len(t, result.Errors, 1)
		require.Equal(t, "invalid_item_name", result.Errors[0].Code)
		require.Contains(t, result.Errors[0].Message, "255")
	}
}
