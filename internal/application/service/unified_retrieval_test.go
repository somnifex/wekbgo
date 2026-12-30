package service

import (
	"github.com/somnifex/wekbgo/internal/types"
	"testing"
)

func TestUnifiedVotes(t *testing.T) {
	h := types.UnifiedHit{ID: "x"}
	hits := fuseEvidence(nil, "hybrid", []types.UnifiedHit{h, h})
	hits = fuseEvidence(hits, "graph", []types.UnifiedHit{h})
	if len(hits) != 1 || hits[0].Score != 2.0/61 || len(hits[0].Sources) != 2 {
		t.Fatal(hits)
	}
}
func TestUnifiedProofs(t *testing.T) {
	a := &types.GraphNode{KnowledgeID: "doc", Chunks: []string{"a"}}
	b := &types.GraphNode{KnowledgeID: "doc", Chunks: []string{"b"}}
	rows := map[string]types.UnifiedHit{"a": {Doc: "doc"}, "b": {Doc: "doc"}, "c": {Doc: "doc", Revision: 2, Content: "source"}}
	step := types.GraphStep{From: a, To: b, Chunks: []string{"c"}}
	if verifiedStep(step, rows) {
		t.Fatal("legacy edge accepted")
	}
	step.Proofs = []string{types.GraphEvidenceStamp("c", 2, "source")}
	if !verifiedStep(step, rows) {
		t.Fatal("valid edge rejected")
	}
	rows["c"] = types.UnifiedHit{Doc: "doc", Revision: 3, Content: "source"}
	if verifiedStep(step, rows) {
		t.Fatal("stale edge accepted")
	}
}
func TestWikiRestrictedBeforeMatching(t *testing.T) {
	r := retrievalScope{kb: &types.KnowledgeBase{ID: "kb"}, documents: []string{"a"}}
	p := types.WikiPage{KnowledgeBaseID: "kb", Status: "published", SourceRefs: types.StringArray{"a|A", "b|B"}, Title: "private"}
	if c, e := r.visiblePage(nil, p); e != nil || c != nil {
		t.Fatal(c, e)
	}
}
