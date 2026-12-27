package access

import (
	"github.com/somnifex/wekbgo/internal/application/access/policy"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestAccessLevels(t *testing.T) {
	all := policy.AllKBActions()
	var assignable []policy.Action
	for _, a := range all {
		if a.Assignable() {
			assignable = append(assignable, a)
		}
	}
	for _, tc := range []struct {
		actions []policy.Action
		level   string
		limited bool
	}{
		{readerBaseline, "read", false}, {writerBaseline, "write", false}, {assignable, "manage", false}, {all, "full", false},
		{[]policy.Action{policy.KBView, policy.AssetDownload}, "read", true},
		{[]policy.Action{policy.KBView, policy.ContentView, policy.ContentEdit}, "write", true},
		{[]policy.Action{policy.KBView, policy.AssetUpload}, "custom", false},
		{[]policy.Action{policy.KBView, policy.KBConfigure}, "manage", true},
	} {
		set := map[policy.Action]bool{}
		for _, a := range tc.actions {
			set[a] = true
		}
		level, limited := classifyKBAccess(all, set)
		require.Equal(t, tc.level, level)
		require.Equal(t, tc.limited, limited)
	}
}
