package types

import (
	"errors"
	"slices"
	"strings"
)

const TypeAssociationBuild = "association:build"

type AssociationRequest struct {
	Mode      string   `json:"mode"`
	Targets   []string `json:"targets"`
	Operation string   `json:"operation,omitempty"`
	Key       string   `json:"-"`
	ParentID  string   `json:"-"`
	Cursor    string   `json:"-"`
	Documents []string `json:"-"`
}

func (r *AssociationRequest) Normalize() error {
	if len(r.Key) > 128 || strings.TrimSpace(r.Key) == "" {
		return errors.New("invalid Idempotency-Key")
	}
	switch r.Mode {
	case "incremental", "full":
	case "index", "repair_links", "repair_structure":
		if !slices.Equal(r.Targets, []string{"wiki"}) {
			return errors.New("operation requires Wiki only")
		}
	default:
		return errors.New("invalid build mode")
	}
	if len(r.Targets) < 1 || len(r.Targets) > 2 {
		return errors.New("invalid build targets")
	}
	slices.Sort(r.Targets)
	for i, target := range r.Targets {
		if target != "wiki" && target != "graph" || i > 0 && target == r.Targets[i-1] {
			return errors.New("invalid build target")
		}
	}
	return nil
}

type AssociationRun struct {
	ID          string `json:"id"`
	KB          string `json:"knowledge_base_id"`
	Creator     string `json:"-"`
	Mode        string `json:"mode"`
	Targets     string `json:"targets"`
	ParentID    string `json:"parent_id,omitempty"`
	RequestKey  string `json:"-"`
	RequestHash string `json:"-"`
	Snapshot    int64  `json:"snapshot"`
	Config      string `json:"-"`
	State       string `json:"state"`
	Epoch       int64  `json:"-"`
	Lease       int64  `json:"-"`
	Created     int64  `json:"created"`
	Completed   int64  `json:"completed,omitempty"`
	Total       int    `json:"total"`
	Finished    int    `json:"finished"`
	Failed      int    `json:"failed"`
	Pages       int    `json:"pages"`
	Candidates  int    `json:"candidates"`
}

func (r AssociationRun) Has(target string) bool {
	return slices.Contains(strings.Split(r.Targets, ","), target)
}
func (r AssociationRun) Active() bool {
	return r.State == "pending" || r.State == "running" || r.State == "canceling"
}

type AssociationRunItem struct {
	ID          string `json:"id"`
	RunID       string `json:"run_id"`
	Kind        string `json:"kind"`
	ObjectType  string `json:"object_type"`
	ObjectID    string `json:"object_id"`
	Revision    string `json:"-"`
	Generation  string `json:"-"`
	Seq         int64  `json:"-"`
	State       string `json:"state"`
	Reason      string `json:"reason,omitempty"`
	CursorValue string `json:"-"`
}
