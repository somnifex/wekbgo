package handler

import (
	"encoding/json"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
)

func TestUpdateKBChunkingPresence(t *testing.T) {
	for i, body := range []string{
		`{"config":{"wiki_config":{}}}`,
		`{"config":{"chunking_config":null}}`,
		`{"config":{"chunking_config":{"chunk_overlap":0,"parser_engine_rules":[],"table_metadata_instructions":""}}}`,
	} {
		var req UpdateKnowledgeBaseRequest
		if err := json.Unmarshal([]byte(body), &req); err != nil {
			t.Fatal(err)
		}
		base := types.ChunkingConfig{ChunkSize: 768, ChunkOverlap: 68, TableMetadataInstructions: "keep", ParserEngineRules: []types.ParserEngineRule{{Engine: "simple"}}}
		if err := req.mergeChunking(base); err != nil {
			t.Fatal(err)
		}
		got := req.Config.ChunkingConfig
		if i < 2 {
			if got != nil {
				t.Fatal(body)
			}
			continue
		}
		if got == nil {
			t.Fatal(body)
		}
		if got.ChunkSize != 768 || got.ChunkOverlap != 0 || len(got.ParserEngineRules) != 0 || got.TableMetadataInstructions != "" {
			t.Fatalf("%s: %+v", body, got)
		}
	}
}
