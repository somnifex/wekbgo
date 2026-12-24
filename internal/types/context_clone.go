package types

import "sort"

var contextCloneAcrossDetach = map[ContextKey]bool{
	SessionIDContextKey:  true,
	CallerContextKey:     true,
	KBGrantsContextKey:   true,
	KBTransferContextKey: true,
	UserContextKey:       true,
	UserIDContextKey:     true,
	PrincipalContextKey:  true,
	// How the principal was authenticated. Background work that creates a
	// session (SSE clone) must stamp the same source the request had.
	PrincipalAuthSourceContextKey: true,
	IdentityMappingVersionKey:     true,
	SystemAdminContextKey:         true,
	// Per-API-key operation and KB scopes: a restriction, so dropping it would
	// hand background work broader reach than the key it came from.
	APIKeyScopeContextKey: true,
	// Display identity for which API key initiated work. Not a grant; dropping
	// it would only lose activity attribution on detached goroutines.
	AuditAPIKeyContextKey: true,

	// The request's own admission members. Not a grant: it only exempts
	// members this turn holds itself, by unique token, from a rebuild check.
	// Dropping it would make detached QA work wait on its own turn.
	SandboxAdmissionExemptContextKey: true,

	// Embed callers: the visitor id isolates embed OAuth and bound visitor
	// session ownership, so losing either would merge visitors together.
	EmbedQueryContextKey:        true,
	EmbedVisitorContextKey:      true,
	EmbedBoundVisitorContextKey: true,

	// Diagnostics and presentation that background work is expected to keep.
	// The Langfuse trace in particular must stay alive so the LLM / embedder /
	// reranker / VLM / ASR wrappers attach their generations to the trace
	// GinMiddleware opened, rather than each auto-creating an orphan.
	LoggerContextKey:        true,
	RequestIDContextKey:     true,
	LanguageContextKey:      true,
	LangfuseTraceContextKey: true,

	// The agent-level opt-out from long-term memory. Recall is gated inside
	// the QA services, but extraction, the explicit "remember this" route and
	// document affinity all run from a context descended from a CloneContext.
	// Dropping this key would let an agent that cannot read memory keep
	// writing to it.
	MemoryDisabledContextKey: true,

	// Marks model calls as coming from an asynq worker so the per-model chat
	// concurrency governor throttles them, leaving interactive chat latency
	// alone. Document ingestion detaches mid-flight — knowledge_create hands
	// processChunks to a goroutine on a cloned context, and processChunks is
	// what vectorises every chunk. Dropping the mark there would let exactly
	// the ingestion storm the governor exists to contain run past it. Keeping
	// it can only over-throttle a context that is background by definition.
	BackgroundTaskContextKey: true,
	// Marks a channel that cannot resolve an in-conversation MCP OAuth prompt
	// (an IM bot has no live client to click "Authorize"). Dropping it makes
	// the agent block on the OAuth wait for every unauthorized service instead
	// of emitting its one-shot notice, so the failure is a stalled reply.
	// A detached context has no live client either, which is what this says.
	MCPOAuthNonInteractiveContextKey: true,
	// Whether anyone can answer the run's prompts. Dropping it reads as
	// unattended, which refuses an approval an attended run could have asked.
	RunModeContextKey: true,
	// The run's access level. Dropping it reads as auto_write, which would
	// let a lower-level run's MCP writes through without asking.
	AccessLevelContextKey: true,
	// Where the run's grants live. Dropping it only asks again.
	GrantScopeContextKey:         true,
	StandingGrantScopeContextKey: true,

	// ---- Deliberately does not survive a detach ----
	//
	// false here is a decision, not an oversight: each of these describes one
	// request, one call or one attachment rather than the caller, so carrying
	// it into detached work would describe that work wrongly.

	// Labels for a single model request, set immediately before the call by
	// every call site that has an opinion. An inherited label is worse than no
	// label, because usage is aggregated by purpose and a background call
	// would be filed under whatever its parent was doing.
	LLMCallPurposeContextKey:             false,
	LLMPromptPrefixFingerprintContextKey: false,
	// Who is authoring one wiki page write. Absent deliberately means the wiki
	// ingest pipeline, which is what detached work should look like; an
	// inherited "user" would attribute a background rewrite to a person.
	WikiEditSourceContextKey: false,
	// One write's licence to remove table rows the stored page still has. A
	// grant, and a detach must not widen it: the marker is put on the context
	// immediately around a single write by a caller that knows the removal is
	// deliberate, so it means nothing on any other context.
	WikiShrinkAllowedContextKey: false,
	// The parser engine resolved from one agent's ChatParserEngineRules for
	// one attachment's file type. Read by the attachment processor on the same
	// context that set it, and meaningless for anything else.
	ChatParserEngineContextKey: false,
	// The authenticated embed channel. Every reader takes it straight off the
	// request context inside the embed handler that authenticated it; nothing
	// downstream of a detach reads it.
	EmbedChannelContextKey: false,
	// The authenticated MCP endpoint. Read only by the MCP tool handlers on
	// the request context that authenticated it.
	MCPEndpointContextKey: false,
}

// ContextKeysClonedAcrossDetach returns the keys logger.CloneContext carries
// into a detached context, sorted so the result does not depend on map order.
func ContextKeysClonedAcrossDetach() []ContextKey {
	keys := make([]ContextKey, 0, len(contextCloneAcrossDetach))
	for key, clone := range contextCloneAcrossDetach {
		if clone {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys
}

// ContextCloneDecision reports whether the key survives a detach, and whether
// any decision has been recorded for it at all. The second return value is
// what the coverage test uses to tell a deliberate false from an omission.
func ContextCloneDecision(key ContextKey) (clone bool, declared bool) {
	clone, declared = contextCloneAcrossDetach[key]
	return clone, declared
}
