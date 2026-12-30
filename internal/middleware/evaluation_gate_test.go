package middleware

import (
	"github.com/somnifex/wekbgo/internal/types"
	"testing"
)

func TestEvaluationRequiresBoth(t *testing.T) {
	a := NewAPIKeyRouteAuthorizer()
	p := APIKeyRoutePolicy{RequireAll: true}.WithCapability(types.APIKeyCapabilityRetrieve).WithCapability(types.APIKeyCapabilityRunEvaluations)
	a.Register("POST", "/test", p)
	for _, caps := range []types.StringArray{{"retrieve"}, {"run_evaluations"}, {"retrieve", "run_evaluations"}} {
		scope := types.APIKeyScope{KeyID: 1, ScopeType: types.APIKeyScopeApplication, KnowledgeBaseIDs: types.StringArray{"kb"}, Capabilities: caps}
		if (a.authorize(scope, "POST", "/test") == nil) != (len(caps) == 2) {
			t.Fatal(caps)
		}
	}
}
