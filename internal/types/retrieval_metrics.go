package types

import "math"

type RankingMetrics struct {
	Hit           float64 `json:"hit"`
	Recall        float64 `json:"recall"`
	Precision     float64 `json:"precision"`
	RR            float64 `json:"rr"`
	NDCG          float64 `json:"ndcg"`
	Complete      float64 `json:"complete"`
	FalsePositive bool    `json:"false_positive"`
}

// ScoreRanking preserves positions, including duplicates and unjudged hits.
func ScoreRanking(ranked, expected []string, k int) RankingMetrics {
	var m RankingMetrics
	if k <= 0 {
		return m
	}
	gold := map[string]bool{}
	for _, id := range expected {
		gold[id] = true
	}
	total := len(gold)
	if total == 0 {
		m.FalsePositive = len(ranked) > 0
		return m
	}
	ideal := 0.0
	for i := 0; i < min(k, total); i++ {
		ideal += 1 / math.Log2(float64(i+2))
	}
	for i, id := range ranked[:min(k, len(ranked))] {
		if !gold[id] {
			continue
		}
		delete(gold, id)
		if m.Hit == 0 {
			m.Hit = 1
			m.RR = 1 / float64(i+1)
		}
		m.NDCG += 1 / math.Log2(float64(i+2))
	}
	m.Precision = float64(total-len(gold)) / float64(k)
	m.Recall = float64(total-len(gold)) / float64(total)
	if len(gold) == 0 {
		m.Complete = 1
	}
	m.NDCG /= ideal
	return m
}

type RetrievalTest struct {
	Search   UnifiedQuery `json:"search"`
	Kind     string       `json:"kind"`
	Expected []string     `json:"expected"`
	NoAnswer bool         `json:"no_answer"`
}

func (t RetrievalTest) Ranked(out *UnifiedResult) []string {
	ids := []string{}
	switch t.Kind {
	case "section":
		for _, p := range out.Pages {
			ids = append(ids, p.ID+"#"+p.Section)
		}
	case "wiki":
		for _, p := range out.Pages {
			ids = append(ids, p.ID)
		}
	case "path":
		for _, p := range out.Paths {
			ids = append(ids, p.ID)
		}
	case "target":
		for _, p := range out.Paths {
			ids = append(ids, p.Target)
		}
	case "document", "chunk", "faq", "evidence":
		for _, h := range out.Results {
			if t.Kind == "document" {
				ids = append(ids, h.Doc)
			} else {
				ids = append(ids, h.ID)
			}
		}
	default:
		return nil
	}
	return ids
}
