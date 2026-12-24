package database

import (
	"testing"

	"github.com/golang-migrate/migrate/v4/source"
	"github.com/stretchr/testify/require"
)

func TestMigrationSourcesHaveUniqueVersions(t *testing.T) {
	root := sqliteRepoRoot(t)
	chdirAndRestore(t, root)
	migrations, err := source.Open("file://migrations/versioned")
	require.NoError(t, err)
	require.NoError(t, migrations.Close())
}
