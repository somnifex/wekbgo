package types

import (
	"fmt"
	"slices"
	"strings"
)

type UnifiedQuery struct {
	Query       string         `json:"query"`
	KBs         []string       `json:"knowledge_base_ids"`
	Documents   []string       `json:"knowledge_ids,omitempty"`
	Mode        string         `json:"mode"`
	Sources     []string       `json:"sources,omitempty"`
	TopK        int            `json:"top_k"`
	Rerank      *RerankOptions `json:"rerank,omitempty"`
	Diagnostics bool           `json:"include_diagnostics"`
	Wiki        WikiOptions    `json:"wiki"`
	Graph       PathOptions    `json:"graph"`
}
type WikiOptions struct {
	MaxDepth  *int `json:"max_depth,omitempty"`
	SeedLimit int  `json:"seed_limit"`
}
type PathOptions struct {
	Starts       []string `json:"starts,omitempty"`
	Target       string   `json:"target,omitempty"`
	Direction    string   `json:"direction"`
	Relations    []string `json:"relations,omitempty"`
	MaxHops      int      `json:"max_hops"`
	MaxPaths     int      `json:"max_paths"`
	Intersection bool     `json:"intersection"`
}

func (q *UnifiedQuery) Normalize() error {
	q.Query = strings.TrimSpace(q.Query)
	if q.Mode == "" {
		q.Mode = "auto"
	}
	if q.TopK == 0 {
		q.TopK = 10
	}
	if q.Graph.Direction == "" {
		q.Graph.Direction = "both"
	}
	if q.Graph.MaxHops == 0 {
		q.Graph.MaxHops = 2
	}
	if q.Graph.MaxPaths == 0 {
		q.Graph.MaxPaths = 5
	}
	if q.Wiki.SeedLimit == 0 {
		q.Wiki.SeedLimit = 5
	}
	if q.Wiki.MaxDepth == nil {
		d := 1
		q.Wiki.MaxDepth = &d
	}
	if q.Query == "" || len([]rune(q.Query)) > 2048 || len(q.KBs) < 1 || len(q.KBs) > 32 || len(q.Documents) > 20 || q.TopK < 1 || q.TopK > 100 {
		return fmt.Errorf("invalid query, knowledge scope or top_k")
	}
	if !slices.Contains([]string{"auto", "combined", "wiki", "hybrid", "graph"}, q.Mode) || len(q.Sources) > 0 && q.Mode != "combined" {
		return fmt.Errorf("invalid mode or sources")
	}
	if len(q.Graph.Target) > 512 || !slices.Contains([]string{"out", "in", "both"}, q.Graph.Direction) || q.Graph.MaxHops < 1 || q.Graph.MaxHops > 4 || q.Graph.MaxPaths < 1 || q.Graph.MaxPaths > 20 || len(q.Graph.Starts) > 5 || len(q.Graph.Relations) > 20 || q.Graph.Intersection && len(q.Graph.Starts) < 2 {
		return fmt.Errorf("invalid graph bounds or direction")
	}
	if *q.Wiki.MaxDepth < 0 || *q.Wiki.MaxDepth > 2 || q.Wiki.SeedLimit < 1 || q.Wiki.SeedLimit > 20 {
		return fmt.Errorf("invalid wiki bounds")
	}
	for _, list := range [][]string{q.KBs, q.Documents, q.Graph.Starts, q.Graph.Relations, q.Sources} {
		for i, v := range list {
			if strings.TrimSpace(v) == "" || len(v) > 512 || slices.Contains(list[:i], v) {
				return fmt.Errorf("empty, oversized or duplicate selection")
			}
		}
	}
	for _, s := range q.Sources {
		if s != "hybrid" && s != "wiki" && s != "graph" {
			return fmt.Errorf("unknown source")
		}
	}
	return q.Rerank.Validate()
}

type UnifiedHit struct {
	ID       string         `json:"id"`
	KB       string         `json:"knowledge_base_id"`
	Doc      string         `json:"knowledge_id"`
	Title    string         `json:"knowledge_title"`
	Content  string         `json:"content"`
	Revision int            `json:"revision"`
	Sources  []string       `json:"sources"`
	Ranks    map[string]int `json:"ranks,omitempty"`
	Score    float64        `json:"score,omitempty"`
}
type WikiHit struct {
	Fingerprint string   `json:"-"`
	ID          string   `json:"id"`
	KB          string   `json:"knowledge_base_id"`
	Title       string   `json:"title"`
	Section     string   `json:"section"`
	Snippet     string   `json:"snippet"`
	Depth       int      `json:"depth"`
	Chunks      []string `json:"chunk_ids"`
	Version     int      `json:"version"`
}
type EvidenceEdge struct {
	Generation string   `json:"-"`
	Proofs     []string `json:"-"`
	Source     string   `json:"source"`
	Target     string   `json:"target"`
	Relation   string   `json:"relation"`
	Document   string   `json:"knowledge_id"`
	Chunks     []string `json:"chunk_ids"`
	Reverse    bool     `json:"reverse"`
}
type EvidencePath struct {
	ID     string         `json:"id"`
	KB     string         `json:"knowledge_base_id"`
	Start  string         `json:"start"`
	Target string         `json:"target"`
	Edges  []EvidenceEdge `json:"edges"`
}
type UnifiedResult struct {
	Results   []UnifiedHit       `json:"results"`
	Pages     []WikiHit          `json:"wiki_pages"`
	Paths     []EvidencePath     `json:"graph_paths"`
	Status    map[string]string  `json:"sources"`
	Truncated bool               `json:"truncated"`
	Partial   bool               `json:"partial"`
	Rerank    *RerankDiagnostics `json:"diagnostics,omitempty"`
}
