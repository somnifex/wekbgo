package types

import "testing"

func TestAPIKeyEmptyAndPlatformScopesDenyKnowledge(t *testing.T) {
	for _, scope := range []APIKeyScope{{}, {ScopeType: APIKeyScopePlatform, KnowledgeBaseIDs: StringArray{"kb"}}} {
		if scope.AllowsKnowledgeBase("kb") || scope.AllowsKnowledgeBases([]string{"kb"}) || scope.AllowsKnowledgeBases(nil) {
			t.Fatal("unexpected library access")
		}
	}
}

func TestAPIKeyScopeNormalizeDropsInvalidCapabilities(t *testing.T) {
	scope := APIKeyScope{
		Capabilities: StringArray{"chat", "bogus", "retrieve", "chat"},
	}.Normalize()
	want := StringArray{"chat", "retrieve"}
	if len(scope.Capabilities) != len(want) {
		t.Fatalf("capabilities = %#v, want %#v", scope.Capabilities, want)
	}
	for i := range want {
		if scope.Capabilities[i] != want[i] {
			t.Fatalf("capabilities = %#v, want %#v", scope.Capabilities, want)
		}
	}
}
