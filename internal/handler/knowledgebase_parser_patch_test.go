package handler

import (
	"encoding/json"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
)

func TestApplyParserRoutingPatchRequiresRegisteredEngine(t *testing.T) {
	for _, engine := range []string{"removed_parser_engine", "unknown"} {
		cfg := &types.ChunkingConfig{ChunkSize: 768}
		name := engine
		err := applyParserRoutingPatch(cfg, PatchKnowledgeBaseRequest{ParserFileTypes: []string{"pdf"}, ParserEngine: &name}, map[string]json.RawMessage{})
		if err == nil || cfg.ChunkSize != 768 || len(cfg.ParserEngineRules) != 0 {
			t.Fatalf("engine %q should be rejected without mutating config, got %v %+v", engine, err, cfg)
		}
	}
	for _, engine := range []string{"simple", "builtin", "markitdown", "opendataloader"} {
		cfg := &types.ChunkingConfig{ChunkSize: 768}
		name := engine
		err := applyParserRoutingPatch(cfg, PatchKnowledgeBaseRequest{ParserFileTypes: []string{"pdf"}, ParserEngine: &name}, map[string]json.RawMessage{})
		if err != nil || len(cfg.ParserEngineRules) != 1 || cfg.ParserEngineRules[0].Engine != engine {
			t.Fatalf("engine %q rejected: %v %+v", engine, err, cfg)
		}
	}
}
