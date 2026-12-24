package interfaces

import (
	"context"
	"time"

	"github.com/somnifex/wekbgo/internal/event"
	"github.com/somnifex/wekbgo/internal/types"
)

// SessionService defines the session service interface
type SessionService interface {
	// CreateSession creates a session
	CreateSession(ctx context.Context, session *types.Session) (*types.Session, error)
	GetSession(ctx context.Context, id string) (*types.Session, error)
	GetOwnedSession(ctx context.Context, id string) (*types.Session, error)
	GetSessionByID(ctx context.Context, id string) (*types.Session, error)
	// SetSessionOwnerID assigns sessions.user_id for the given session row.
	SetSessionOwnerID(ctx context.Context, sessionID, ownerID string) error
	// ListEmbedVisitorSessions returns sessions strictly owned by a host-bound
	// embed visitor in a single embed channel, newest first.
	ListEmbedVisitorSessions(
		ctx context.Context, ownerID, channelDescription string, limit int,
	) ([]*types.EmbedVisitorSessionItem, error)
	UpdateSession(ctx context.Context, session *types.Session) error
	// UpdateSessionLastRequestState records the input-bar state used for the
	// most recent QA request on this session. Best-effort: callers should log
	// but not surface failures to the user.
	UpdateSessionLastRequestState(ctx context.Context, sessionID string, state *types.SessionLastRequestState) error
	// DeleteSession deletes a session
	DeleteSession(ctx context.Context, id string) error
	// BatchDeleteSessions deletes multiple sessions by IDs
	BatchDeleteSessions(ctx context.Context, ids []string) error
	DeleteAllSessions(ctx context.Context) error
	ListSessions(ctx context.Context, query *types.SessionListQuery) (*types.PageResult, error)
	// CountSessionsBySource returns the total for a source filter without the
	// Admin+ gate applied by ListSessions (for aggregate stats endpoints).
	CountSessionsBySource(ctx context.Context, query *types.SessionListQuery) (int64, error)
	// SetSessionPinned pins or unpins the session for the current user scope.
	// Returns the number of rows affected; 0 signals "not found" to the handler.
	SetSessionPinned(ctx context.Context, sessionID string, pinned bool) (int64, error)
	// GenerateTitle generates a title for the current conversation
	// modelID: optional model ID to use for title generation (if empty, uses first available KnowledgeQA model)
	GenerateTitle(ctx context.Context, session *types.Session, messages []types.Message, modelID string) (string, error)
	// GenerateTitleAsync generates a title for the session asynchronously
	// It emits an event when the title is generated
	// modelID: optional model ID to use for title generation (if empty, uses first available KnowledgeQA model)
	GenerateTitleAsync(ctx context.Context, session *types.Session, userQuery string, modelID string, eventBus *event.EventBus)
	// KnowledgeQA performs knowledge-based question answering.
	// Events are emitted through eventBus (references, answer chunks, completion).
	KnowledgeQA(ctx context.Context, req *types.QARequest, eventBus *event.EventBus) error
	// KnowledgeQAByEvent performs knowledge-based question answering by event
	KnowledgeQAByEvent(ctx context.Context, chatManage *types.ChatManage, eventList []types.EventType) error
	SearchKnowledge(
		ctx context.Context,
		knowledgeBaseIDs []string,
		knowledgeIDs []string,
		tagScopes []types.TagScope,
		query string,
		opts *types.KnowledgeSearchOptions,
	) (*types.RetrievalResult, error)
	// AgentQA performs agent-based question answering with conversation history and streaming support.
	AgentQA(ctx context.Context, req *types.QARequest, eventBus *event.EventBus) error
}

// SessionRepository defines the session repository interface
type SessionRepository interface {
	// Create creates a session
	Create(ctx context.Context, session *types.Session) (*types.Session, error)
	Get(ctx context.Context, userID string, id string) (*types.Session, error)
	GetByID(ctx context.Context, id string) (*types.Session, error)
	// GetIMPlatform returns the IM platform bound to a session via
	// im_channel_sessions, or "" when the session has no IM mapping. Used to
	// classify a session's origin folder on read without a full list query.
	GetIMPlatform(ctx context.Context, sessionID string) (string, error)

	// QueryPaged lists sessions with filters, user-scoped ownership and pin-aware ordering.
	QueryPaged(ctx context.Context, q *types.SessionListQuery) ([]*types.SessionListItem, int64, error)
	Update(ctx context.Context, session *types.Session, userID string) (int64, error)
	SetOwnerID(ctx context.Context, id, ownerID string) (int64, error)
	// ListByExactOwnerAndDescription returns normal sessions strictly matching
	// non-empty user_id, and description, newest first.
	ListByExactOwnerAndDescription(
		ctx context.Context, ownerID, description string, limit int,
	) ([]*types.EmbedVisitorSessionItem, error)
	// UpdateLastRequestState persists the most recent input-bar state for a
	// session (agent, model, KB scope, etc.) so the chat UI can restore it
	// when the session is reopened. Scope rules match Update.
	UpdateLastRequestState(ctx context.Context, userID string, sessionID string, state *types.SessionLastRequestState) (int64, error)
	SetPinned(ctx context.Context, userID string, id string, pinned bool) (int64, error)
	Delete(ctx context.Context, userID string, id string) (int64, error)
	BatchDelete(ctx context.Context, userID string, ids []string) (int64, error)

	// CreateForked persists a forked session and its copied history atomically.
	CreateForked(ctx context.Context, session *types.Session, messages []*types.Message) error
	// UpdateForkBootstrap overwrites a session's fork bootstrap. Passing nil clears it.
	UpdateForkBootstrap(ctx context.Context, sessionID string, b *types.ForkBootstrap) error
	// ListUnconsumedForks returns fork bootstraps the snapshot reaper should
	// try to retire: unopened forks older than olderThan, plus consumed forks
	// that still name a snapshot.
	ListUnconsumedForks(ctx context.Context, olderThan time.Time) ([]*types.Session, error)
	// HasOtherUnconsumedForkSnapshot reports whether another session still
	// needs snapshotID to boot. excludeSessionID is the row currently being
	// consumed or reaped.
	HasOtherUnconsumedForkSnapshot(ctx context.Context, snapshotID, excludeSessionID string) (bool, error)
	// UnconsumedForkSnapshotHolders returns session IDs that still need
	// snapshotID to provision. The reaper uses this to avoid deleting a
	// snapshot while a fork within retention still depends on it.
	UnconsumedForkSnapshotHolders(ctx context.Context, snapshotID string) ([]string, error)
	// CreateForkSnapshotLease records a provider snapshot ID before the forked
	// session row exists, so a crash or CreateForked failure cannot hide it
	// from the reaper.
	CreateForkSnapshotLease(ctx context.Context, lease *types.ForkSnapshotLease) error
	// DeleteForkSnapshotLease drops a lease after the session owns the
	// snapshot, or after the snapshot itself has been deleted.
	DeleteForkSnapshotLease(ctx context.Context, snapshotID string) error
	// ListStaleForkSnapshotLeases returns leases older than olderThan.
	ListStaleForkSnapshotLeases(ctx context.Context, olderThan time.Time) ([]*types.ForkSnapshotLease, error)
}
