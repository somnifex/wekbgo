// Package catalogtest provides pre-upgrade protocol fixtures for model tests.
package catalogtest

import (
	"testing"

	modelruntime "github.com/somnifex/wekbgo/internal/models/runtime"
)

// UseLegacy installs the catalog only for the lifetime of the requesting test.
func UseLegacy(t *testing.T) {
	t.Helper()
	fixture, err := modelruntime.LegacyCatalog("../../../scripts/migrations/catalog-v1.json", "")
	if err != nil {
		t.Fatal(err)
	}
	before := modelruntime.SnapshotCurrent()
	t.Cleanup(func() { modelruntime.RestoreSnapshot(before) })
	modelruntime.RestoreSnapshot(fixture.SnapshotCurrent())
}
