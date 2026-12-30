package types

type EntityMapping struct {
	ID              string `json:"id"`
	KB              string `json:"knowledge_base_id"`
	LeftDoc         string `json:"left_doc"`
	LeftName        string `json:"left_name"`
	LeftGeneration  string `json:"-"`
	RightGeneration string `json:"-"`
	Basis           string `json:"-"`
	LeftRevision    string `json:"-"`
	RightDoc        string `json:"right_doc"`
	RightName       string `json:"right_name"`
	RightRevision   string `json:"-"`
}

func (EntityMapping) TableName() string { return "graph_entity_mappings" }
