package access

import (
	"context"
	"fmt"

	"github.com/somnifex/wekbgo/internal/application/access/policy"

	"github.com/somnifex/wekbgo/internal/types"
)

// KBTransferOperation selects the source and destination permission contract.
type KBTransferOperation string

// Supported knowledge-base transfer operations.
const (
	KBTransferClone KBTransferOperation = "clone"
	KBTransferMove  KBTransferOperation = "move"
)

type kbTransferGrant struct {
	caller                            types.Caller
	source, target, taskID, creatorID string
	operation                         KBTransferOperation
	create                            bool
}

// WithKBTransfer admits a pair of resources after the entry point has resolved
// the source and destination grants and applied its creator/role policy. A new
// clone destination must be a server-reserved ID; it is not an existing KB.
func WithKBTransfer(
	ctx context.Context,
	source, target *types.KnowledgeBase,
	operation KBTransferOperation,
	taskID string,
	create bool,
) (context.Context, error) {

	if taskID == "" {
		return ctx, ErrForbidden
	}
	if err := validateTransferPair(source, target, operation, create); err != nil {
		return ctx, err
	}
	if err := transferAPIScope(ctx, source.ID, target.ID, operation, create); err != nil {
		return ctx, err
	}
	if ok, err := CheckPolicy(ctx, source.ID, policy.AssetDownload); err != nil || !ok {
		return ctx, ErrForbidden
	}
	if operation == KBTransferMove {
		if ok, err := CheckPolicy(ctx, source.ID, policy.ContentEdit); err != nil || !ok {
			return ctx, ErrForbidden
		}
		if ok, err := CheckPolicy(ctx, source.ID, policy.ContentDelete); err != nil || !ok {
			return ctx, ErrForbidden
		}
	}
	if !create {
		if operation == KBTransferClone {
			if ok, err := CheckPolicy(ctx, target.ID, policy.ContentDelete); err != nil || !ok {
				return ctx, ErrForbidden
			}
		}
		if ok, err := CheckPolicy(ctx, target.ID, policy.ContentEdit); err != nil || !ok {
			return ctx, ErrForbidden
		}
	}
	required := types.KBRead
	if operation == KBTransferMove {
		required = types.KBWrite
	}
	if !HasKBGrant(ctx, source.ID, required) ||
		(!create && !HasKBGrant(ctx, target.ID, types.KBWrite)) {
		return ctx, ErrForbidden
	}
	return withTransferGrant(ctx, source, target, operation, taskID, create, false), nil
}

// WithKBTransferTask continues an admitted task. Both KBs must first be loaded
// with their persisted owners (or a reserved new clone destination).
func WithKBTransferTask(
	ctx context.Context,
	source, target *types.KnowledgeBase,
	operation KBTransferOperation,
	taskID string,
	create bool,
) (context.Context, error) {
	if taskID == "" || authenticatedRequest(ctx) {
		return ctx, ErrForbidden
	}
	if err := validateTransferPair(source, target, operation, create); err != nil {
		return ctx, err
	}
	row, ok := ctx.Value(verifiedTransferKey{}).(TaskScope)
	if !ok || row.ID != taskID || row.SourceID != source.ID || row.TargetID != target.ID || row.CreateTarget != create ||
		(operation == KBTransferClone && row.Kind != types.TypeKBClone) || (operation == KBTransferMove && row.Kind != types.TypeKnowledgeMove) {
		return ctx, ErrForbidden
	}
	return withTransferGrant(ctx, source, target, operation, taskID, create, true), nil
}

func withTransferGrant(
	ctx context.Context,
	source, target *types.KnowledgeBase,
	operation KBTransferOperation,
	taskID string,
	create, task bool,
) context.Context {
	caller := types.CallerFromContext(ctx)
	grant := kbTransferGrant{
		caller:    caller,
		source:    source.ID,
		target:    target.ID,
		taskID:    taskID,
		creatorID: target.CreatorID,
		operation: operation,
		create:    create,
	}
	required := types.KBRead
	if operation == KBTransferMove {
		required = types.KBWrite
	}
	ctx = context.WithValue(ctx, types.KBGrantsContextKey, []kbGrant{
		{caller: caller, kbID: source.ID, permission: required, task: task},
		{caller: caller, kbID: target.ID, permission: types.KBWrite, task: task},
	})
	return context.WithValue(ctx, types.KBTransferContextKey, grant)
}

// RequireKBTransfer consumes the exact caller, operation and resource-pair grant.
func RequireKBTransfer(ctx context.Context, source, target *types.KnowledgeBase, operation KBTransferOperation) error {
	grant, ok := ctx.Value(types.KBTransferContextKey).(kbTransferGrant)
	if !ok || grant.caller != types.CallerFromContext(ctx) || grant.operation != operation {
		return ErrForbidden
	}
	if err := validateTransferPair(source, target, operation, grant.create); err != nil {
		return err
	}
	if grant.source != source.ID || grant.target != target.ID {
		return ErrForbidden
	}
	return transferAPIScope(ctx, source.ID, target.ID, operation, grant.create)
}

// CloneDestination exposes only the destination already admitted by the
// request/worker; CopyKnowledgeBase cannot turn an empty ID into ambient write.
func CloneDestination(ctx context.Context, sourceID string) (id string, create bool, creatorID string, err error) {
	g, ok := ctx.Value(types.KBTransferContextKey).(kbTransferGrant)
	if !ok || g.caller != types.CallerFromContext(ctx) || g.operation != KBTransferClone || g.source != sourceID {
		return "", false, "", ErrForbidden
	}
	return g.target, g.create, g.creatorID, nil
}

// TransferTaskID returns the admitted operation identity for retry checkpoints.
func TransferTaskID(ctx context.Context) string {
	g, ok := ctx.Value(types.KBTransferContextKey).(kbTransferGrant)
	if !ok || g.caller != types.CallerFromContext(ctx) {
		return ""
	}
	return g.taskID
}

func validateTransferPair(
	source, target *types.KnowledgeBase,
	operation KBTransferOperation,
	create bool,
) error {
	if source == nil || target == nil || source.ID == "" || target.ID == "" {
		return ErrForbidden
	}
	if source.ID == target.ID {
		return fmt.Errorf("source and target knowledge bases must differ")
	}
	if operation != KBTransferClone && operation != KBTransferMove || create && operation != KBTransferClone {
		return ErrForbidden
	}
	return nil
}

func transferAPIScope(
	ctx context.Context,
	sourceID, targetID string,
	operation KBTransferOperation,
	create bool,
) error {
	ids := []string{sourceID}
	if !create {
		ids = append(ids, targetID)
	}
	if err := types.AuthorizeAPIKeyKnowledgeBases(ctx, ids...); err != nil {
		return err
	}
	capability := types.APIKeyCapabilityManageKnowledgeBases
	if operation == KBTransferMove {
		capability = types.APIKeyCapabilityIngest
	}
	if scope, ok := types.APIKeyScopeFromContext(ctx); ok &&
		!scope.HasCapability(capability) {
		return ErrForbidden
	}
	return nil
}

// ValidateKBTransferCompatibility is shared by synchronous admission and task
// execution, so invalid modes/configurations fail before resource mutations.
func ValidateKBTransferCompatibility(
	source, target *types.KnowledgeBase,
	operation KBTransferOperation,
	mode string,
) error {
	if source == nil || target == nil {
		return ErrNotFound
	}
	if source.ID == target.ID {
		return fmt.Errorf("source and target knowledge bases must differ")
	}
	if source.Type != target.Type {
		return fmt.Errorf("source and target knowledge bases must have the same type")
	}
	if source.EmbeddingModelID != target.EmbeddingModelID {
		return fmt.Errorf("source and target knowledge bases use different embedding models")
	}
	if operation == KBTransferMove && mode != "reuse_vectors" && mode != "reparse" {
		return fmt.Errorf("unknown move mode: %s", mode)
	}
	if (operation == KBTransferClone || mode == "reuse_vectors") && !source.SharesStoreWith(target) {
		return fmt.Errorf("source and target knowledge bases use different vector stores; use reparse mode for moves")
	}
	// A move retains file paths too, so resolving them through another storage
	// instance would make the document unreadable, even when vectors are reparsed.
	if !source.SharesStorageBackendWith(target) {
		return fmt.Errorf("source and target knowledge bases use different storage instances")
	}
	return nil
}
