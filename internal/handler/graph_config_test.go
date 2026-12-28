package handler

import (
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
)

func TestGraphConfigOptionalExamples(t *testing.T) {
	for _, cfg := range []types.ExtractConfig{
		{Enabled: true},
		{Enabled: true, Text: "A"},
		{Enabled: true, Tags: []string{"R"}},
		{Enabled: true, CustomInstructions: "提取设备"},
	} {
		if err := validateExtractConfig(&cfg); err != nil {
			t.Fatal(err)
		}
	}
	for _, cfg := range []types.ExtractConfig{
		{Enabled: true, Nodes: []*types.GraphNode{nil}},
		{Enabled: true, Relations: []*types.GraphRelation{nil}},
		{Enabled: true, Relations: []*types.GraphRelation{{Node1: "A", Node2: "B", Type: "R"}}},
	} {
		if validateExtractConfig(&cfg) == nil {
			t.Fatal("expected invalid example to be rejected")
		}
	}
}
