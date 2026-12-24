package access

import (
	"context"
	"errors"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

type fileCatalog struct{ resource *types.StoredResource }

func (c fileCatalog) ResolvePath(_ context.Context, ref string) (string, *types.StoredResource, error) {
	if c.resource == nil {
		return ref, nil, nil
	}
	return c.resource.PhysicalPath, c.resource, nil
}

type fileBinding struct {
	allowed bool
	err     error
	kb      string
}

func (b *fileBinding) IsReferencedByKnowledgeBase(_ context.Context, kb, _ string) (bool, error) {
	b.kb = kb
	return b.allowed, b.err
}

func TestKBFilesRequireExactGrantAndBinding(t *testing.T) {
	base := context.Background()
	grant := &KBAccess{
		Caller:        types.CallerFromContext(base),
		KnowledgeBase: &types.KnowledgeBase{ID: "kb"},

		authorizedID: "kb", Permission: types.KBRead,
	}
	ctx := grant.Context(base)
	bindings := &fileBinding{allowed: true}
	const ref = "resource://AbCdEfGhIjKlMnOpQrStUv"
	catalog := fileCatalog{
		&types.StoredResource{StorageBackendID: "backend-2", Provider: "local", PhysicalPath: "local://exports/a.png", OriginalName: "a.png"},
	}
	file, err := ResolveKBFile(ctx, grant, "kb", ref, catalog, bindings)
	require.NoError(t, err)
	require.Equal(t, "storage://backend-2/local://exports/a.png", file.Path)
	for _, invalid := range []types.StoredResource{{Provider: "local", PhysicalPath: "local://a.png"}, {StorageBackendID: "a", Provider: "local", PhysicalPath: "storage://b/local://a.png"}} {
		_, err := ResolveKBFile(ctx, grant, "kb", ref, fileCatalog{&invalid}, bindings)
		require.ErrorIs(t, err, ErrNotFound)
	}
	require.Equal(t, "kb", bindings.kb)
	bindings.allowed = false
	_, err = ResolveKBFile(ctx, grant, "kb", ref, catalog, bindings)
	require.ErrorIs(t, err, ErrForbidden, "a file still needs an exact KB binding")
	bindings.allowed = true
	_, err = ResolveKBFile(ctx, grant, "another", ref, catalog, bindings)
	require.ErrorIs(t, err, ErrForbidden)
	_, err = ResolveKBFile(ctx, nil, "kb", ref, catalog, bindings)
	require.ErrorIs(t, err, ErrForbidden, "missing grant")
	bindings.err = errors.New("database unavailable")
	_, err = ResolveKBFile(ctx, grant, "kb", ref, catalog, bindings)
	require.ErrorIs(t, err, bindings.err)
}
