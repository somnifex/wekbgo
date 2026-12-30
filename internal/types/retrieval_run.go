package types

const TypeRetrievalEvaluation = "retrieval:evaluation"

type EvaluationInput struct {
	Name    string          `json:"name"`
	Dataset string          `json:"dataset_id"`
	Version int             `json:"version"`
	Items   []RetrievalTest `json:"items"`
	Search  UnifiedQuery    `json:"search"`
	Runs    []string        `json:"run_ids"`
}
type RetrievalDataset struct {
	ID        string          `json:"id"`
	KB        string          `json:"knowledge_base_id"`
	Version   int             `json:"version"`
	Name      string          `json:"name"`
	Questions string          `json:"-"`
	Items     []RetrievalTest `json:"items,omitempty" gorm:"-"`
}
type RetrievalRun struct {
	ID       string `json:"id"`
	KB       string `json:"knowledge_base_id"`
	Dataset  string `json:"dataset_id"`
	Version  int    `json:"version"`
	Config   string `json:"-"`
	Corpus   string `json:"corpus"`
	State    string `json:"state"`
	Epoch    int    `json:"-"`
	Lease    int64  `json:"-"`
	Created  int64  `json:"created"`
	Total    int    `json:"total"`
	Finished int    `json:"finished"`
}
type RetrievalAnswer struct {
	Position  int                    `json:"position"`
	Kind      string                 `json:"kind"`
	State     string                 `json:"state"`
	Millis    int64                  `json:"ms"`
	NoAnswer  bool                   `json:"no_answer"`
	Truncated bool                   `json:"truncated"`
	Degraded  bool                   `json:"degraded"`
	Metrics   map[int]RankingMetrics `json:"metrics,omitempty"`
	IDs       []string               `json:"ids,omitempty"`
}
