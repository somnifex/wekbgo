package access

import (
	"context"
	"fmt"
	"testing"

	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestTransferAdmissionRequiresIndependentGrants(t *testing.T) {
	source, target := &types.KnowledgeBase{ID: "source"}, &types.KnowledgeBase{ID: "target"}
	ctx := libraryContext("user", "source", "target")
	_, err := WithKBTransfer(ctx, source, target, KBTransferMove, "task", false)
	require.ErrorIs(t, err, ErrForbidden)
	sourceRead, err := ResolveKB(ctx, source, types.KBRead)
	require.NoError(t, err)
	targetRead, err := ResolveKB(ctx, target, types.KBRead)
	require.NoError(t, err)
	reads := targetRead.WithGrant(sourceRead.WithGrant(ctx))
	_, err = WithKBTransfer(reads, source, target, KBTransferClone, "task", false)
	require.ErrorIs(t, err, ErrForbidden, "owner read projection must not authorize target replacement")
	targetWrite, err := ResolveKB(ctx, target, types.KBWrite)
	require.NoError(t, err)
	cloneCtx, err := WithKBTransfer(targetWrite.WithGrant(reads), source, target, KBTransferClone, "task", false)
	require.NoError(t, err)
	require.NoError(t, RequireKBTransfer(logger.CloneContext(cloneCtx), source, target, KBTransferClone))
	require.False(t, HasKBGrant(cloneCtx, source.ID, types.KBWrite))
	_, err = WithKBTransfer(targetWrite.WithGrant(reads), source, target, KBTransferMove, "task", false)
	require.ErrorIs(t, err, ErrForbidden)
}

func TestTransferTaskScopeIsExactAndDoesNotCreateCaller(t *testing.T) {
	source, target := &types.KnowledgeBase{ID: "source"}, &types.KnowledgeBase{ID: "target"}
	_, err := WithKBTransferTask(context.Background(), source, target, KBTransferMove, "task", false)
	require.ErrorIs(t, err, ErrForbidden)
	verified := context.WithValue(context.Background(), verifiedTransferKey{}, TaskScope{ID: "task", SourceID: source.ID, TargetID: target.ID, Kind: types.TypeKnowledgeMove})
	_, err = WithKBTransferTask(verified, source, target, KBTransferMove, "other", false)
	require.ErrorIs(t, err, ErrForbidden)
	ctx, err := WithKBTransferTask(verified, source, target, KBTransferMove, "task", false)
	require.NoError(t, err)
	ctx = logger.CloneContext(ctx)
	require.Empty(t, types.CallerFromContext(ctx).UserID)
	require.NoError(t, RequireKBTransfer(ctx, source, target, KBTransferMove))
	require.ErrorIs(t, RequireKBTransfer(ctx, source, target, KBTransferClone), ErrForbidden)
	require.ErrorIs(
		t,
		RequireKBTransfer(ctx, source, &types.KnowledgeBase{ID: "third"}, KBTransferMove),
		ErrForbidden,
	)
	require.False(t, HasKBGrant(ctx, "third", types.KBRead))
	_, err = WithKBTransferTask(
		ctx,
		source,
		&types.KnowledgeBase{},
		KBTransferMove,
		"task",
		false,
	)
	require.ErrorIs(t, err, ErrForbidden)
	changed := types.WithCaller(ctx, types.Caller{UserID: "different"})
	require.ErrorIs(t, RequireKBTransfer(changed, source, target, KBTransferMove), ErrForbidden)
}

func TestTransferAPICapabilitiesRemainSeparate(t *testing.T) {
	source, target := &types.KnowledgeBase{ID: "source"}, &types.KnowledgeBase{ID: "target"}
	for _, tc := range []struct {
		operation  KBTransferOperation
		capability string
		create     bool
		ids        []string
		allowed    bool
	}{
		{KBTransferClone, "manage_kbs", false, []string{"source", "target"}, true},
		{KBTransferClone, "ingest", false, []string{"source", "target"}, false},
		{KBTransferMove, "ingest", false, []string{"source", "target"}, true},
		{KBTransferMove, "manage_kbs", false, []string{"source", "target"}, false},
		{KBTransferMove, "ingest", false, []string{"source"}, false},
		{KBTransferClone, "manage_kbs", true, []string{"source"}, true},
	} {
		t.Run(
			fmt.Sprintf("%s/%s/create=%v/ids=%d", tc.operation, tc.capability, tc.create, len(tc.ids)),
			func(t *testing.T) {
				kind := types.TypeKnowledgeMove
				if tc.operation == KBTransferClone {
					kind = types.TypeKBClone
				}
				verified := context.WithValue(context.Background(), verifiedTransferKey{}, TaskScope{ID: "task", SourceID: source.ID, TargetID: target.ID, Kind: kind, CreateTarget: tc.create})
				ctx, err := WithKBTransferTask(verified, source, target, tc.operation, "task", tc.create)
				require.NoError(t, err)
				ctx = types.WithAPIKeyScope(
					ctx,
					types.APIKeyScope{Capabilities: types.StringArray{tc.capability}, KnowledgeBaseIDs: tc.ids},
				)
				require.Equal(t, tc.allowed, RequireKBTransfer(ctx, source, target, tc.operation) == nil)
			},
		)
	}
}
