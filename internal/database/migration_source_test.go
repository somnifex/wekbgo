package database

import (
	"os"
	"testing"

	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/stretchr/testify/require"
)

func TestMigrationSourcesHaveUniqueVersions(t *testing.T) {
	root := sqliteRepoRoot(t)
	chdirAndRestore(t, root)
	migrations, err := iofs.New(os.DirFS("migrations/versioned"), ".")
	require.NoError(t, err)
	require.NoError(t, migrations.Close())
}
