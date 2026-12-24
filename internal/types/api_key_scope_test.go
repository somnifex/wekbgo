package types

import (
	"context"
	"testing"
)

func TestAuthorizeAPIKeyKnowledgeTargetsRejectsKnowledgeIDs(t *testing.T) {
	ctx := WithAPIKeyScope(context.Background(), APIKeyScope{
		KnowledgeBaseIDs: StringArray{"kb-1"},
	})
	err := AuthorizeAPIKeyKnowledgeTargets(ctx, []string{"kb-1"}, []string{"doc-1"})
	if err == nil {
		t.Fatal("expected forbidden when knowledge_ids supplied under KB-restricted key")
	}
}

func TestAuthorizeAPIKeyKnowledgeTargetsRejectsUnspecifiedTargets(t *testing.T) {
	ctx := WithAPIKeyScope(context.Background(), APIKeyScope{
		KnowledgeBaseIDs: StringArray{"kb-1"},
	})
	err := AuthorizeAPIKeyKnowledgeTargets(ctx, nil, nil)
	if err == nil {
		t.Fatal("unspecified targets must be denied")
	}
}

func TestAuthorizeAPIKeyOptionalTagIDsRejectsTags(t *testing.T) {
	ctx := WithAPIKeyScope(context.Background(), APIKeyScope{
		KnowledgeBaseIDs: StringArray{"kb-1"},
	})
	err := AuthorizeAPIKeyOptionalTagIDs(ctx, []string{"tag-1"})
	if err == nil {
		t.Fatal("expected forbidden when tag_ids supplied under KB-restricted key")
	}
}

func TestFilterKnowledgeBasesForAPIKeyScopeIntersectsAgentDefaults(t *testing.T) {
	ctx := WithAPIKeyScope(context.Background(), APIKeyScope{
		KnowledgeBaseIDs: StringArray{"kb-1", "kb-2"},
	})
	got, err := FilterKnowledgeBasesForAPIKeyScope(ctx, nil, []string{"kb-2", "kb-3"})
	if err != nil {
		t.Fatalf("FilterKnowledgeBasesForAPIKeyScope returned error: %v", err)
	}
	if len(got) != 1 || got[0] != "kb-2" {
		t.Fatalf("filtered = %#v, want only kb-2", got)
	}
}

func TestFilterKnowledgeBasesForAPIKeyScopeRejectsExplicitOutOfScope(t *testing.T) {
	ctx := WithAPIKeyScope(context.Background(), APIKeyScope{
		KnowledgeBaseIDs: StringArray{"kb-1"},
	})
	_, err := FilterKnowledgeBasesForAPIKeyScope(ctx, []string{"kb-1", "kb-2"}, []string{"kb-1", "kb-2"})
	if err == nil {
		t.Fatal("expected forbidden for explicit out-of-scope kb_ids")
	}
}

func TestScopeHasCapability(t *testing.T) {
	s := APIKeyScope{Capabilities: StringArray{"chat"}}
	if !s.HasCapability(APIKeyCapabilityChat) {
		t.Fatal("expected chat capability to be present")
	}
	if (APIKeyScope{}).HasCapability(APIKeyCapabilityChat) {
		t.Fatal("empty scope must not report chat capability")
	}
	// Unknown capability is never satisfied.
	if s.HasCapability(APIKeyCapability("bogus")) {
		t.Fatal("unknown capability must not be satisfied")
	}
}

func TestNormalizeAPIKeyCapabilities(t *testing.T) {
	got := NormalizeAPIKeyCapabilities(StringArray{
		" Retrieve ",
		"chat",
		"read_agents",
		"manage_kbs",
		"message_history",
		"manage_mcp_services",
		"manage_members",
		"manage_spaces",
		"bogus",
		"",
	})
	want := []string{"retrieve", "chat", "read_agents", "manage_kbs", "message_history", "manage_mcp_services"}
	if len(got) != len(want) {
		t.Fatalf("normalized = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("normalized = %#v, want %#v", got, want)
		}
	}
}
