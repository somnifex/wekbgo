package docparser

import (
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
)

func TestValidateParserEngineRules(t *testing.T) {
	for _, engine := range []string{"builtin", "simple", "mineru", "mineru_cloud", "paddleocr_vl", "paddleocr_vl_cloud", "markitdown", "opendataloader"} {
		if err := ValidateParserEngineRules([]types.ParserEngineRule{{Engine: engine}}); err != nil {
			t.Errorf("registered engine %q rejected: %v", engine, err)
		}
	}
	for _, engine := range []string{"removed_parser_engine", "removed", "missing", " simple", "simple "} {
		if err := ValidateParserEngineRules([]types.ParserEngineRule{{Engine: engine}}); err == nil {
			t.Errorf("unknown engine %q accepted", engine)
		}
	}
	if err := ValidateParserEngineRules(nil); err != nil {
		t.Fatalf("empty rules rejected: %v", err)
	}
}
