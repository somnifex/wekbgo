package types

import "testing"

func TestRankingPositions(t *testing.T) {
	m := ScoreRanking([]string{"x", "x", "a"}, []string{"a"}, 3)
	if m.RR != 1.0/3 || m.Precision != 1.0/3 || m.Recall != 1 || m.NDCG != .5 {
		t.Fatal(m)
	}
	m = ScoreRanking([]string{"a", "a", "b"}, []string{"a", "b"}, 2)
	if m.Recall != .5 || m.Precision != .5 || m.RR != 1 {
		t.Fatal(m)
	}
	if !ScoreRanking([]string{"x"}, nil, 3).FalsePositive || ScoreRanking(nil, nil, 1).FalsePositive {
		t.Fatal("no-answer classification")
	}
}
func TestUnifiedBounds(t *testing.T) {
	for _, q := range []UnifiedQuery{{Query: "  "}, {Query: "q", Graph: PathOptions{MaxHops: 5}}, {Query: "q", TopK: -1}, {Query: "q", Mode: "combined", Sources: []string{"wiki", "wiki"}}, {Query: "q", Graph: PathOptions{Intersection: true}}} {
		q.KBs = []string{"kb"}
		if q.Normalize() == nil {
			t.Fatal(q)
		}
	}
}
