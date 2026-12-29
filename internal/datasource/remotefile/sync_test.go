package remotefile

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/somnifex/wekbgo/internal/datasource"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestRemoteFileRoots(t *testing.T) {
	c := config{kind: types.ConnectorTypeFTP}
	_, err := c.roots(nil, true)
	require.ErrorIs(t, err, datasource.ErrInvalidConfig)
	for _, id := range []string{"/../a", "/x/..", "not-absolute", "/x\r\n", "/x//a"} {
		_, err = c.decode(id)
		require.Error(t, err)
	}
	for _, recursive := range []bool{false, true} {
		roots, err := c.roots([]string{"/docs", "/docs/sub", "/docs", "/docs2"}, recursive)
		require.NoError(t, err)
		if recursive {
			require.Equal(t, []string{"/docs", "/docs2"}, roots)
		} else {
			require.Equal(t, []string{"/docs", "/docs/sub", "/docs2"}, roots)
		}
	}
	c = config{kind: types.ConnectorTypeS3Source, prefix: "team/"}
	obj := c.id(entry{name: "/报告"})
	dir := c.id(entry{name: "/报告/", dir: true})
	roots, err := c.roots([]string{obj, dir, c.id(entry{name: "/报告//a.md"})}, true)
	require.NoError(t, err)
	require.Equal(t, []string{"/报告", "/报告/"}, roots)
	_, err = c.decode(c.id(entry{name: "/../outside"}))
	require.Error(t, err)
}

type testReader struct {
	reader
	files []entry
	fail  bool
}

func (r *testReader) stat(context.Context, string) (entry, error) {
	return entry{name: "/", dir: true}, nil
}
func (r *testReader) list(context.Context, string, string, int) ([]entry, string, error) {
	return r.files, "", nil
}
func (r *testReader) download(context.Context, entry, int64) ([]byte, error) {
	if r.fail {
		return nil, errTransfer
	}
	return []byte("text"), nil
}

func TestRemoteFileIncremental(t *testing.T) {
	c := config{kind: types.ConnectorTypeWebDAV}
	r := &testReader{files: []entry{{name: "/a.md", size: 4, tag: "a"}, {name: "/.hidden.md", size: 4}, {name: "/a.txt", size: 4}}}
	f, err := filters(map[string]any{"skip_hidden": true, "include_extensions": "MD"})
	require.NoError(t, err)
	var cur *types.SyncCursor
	run := func() []types.FetchedItem {
		h := &collector{}
		cur, err = c.walk(t.Context(), r, []string{"/"}, f, cur, h)
		require.NoError(t, err)
		return h.items
	}
	items := run()
	require.Len(t, items, 1)
	require.Equal(t, "text", string(items[0].Content))
	require.Empty(t, run())
	r.files[0].tag = "b"
	r.fail = true
	require.Equal(t, "remote_download_failed", run()[0].Metadata["error_reason_code"])
	r.fail = false
	require.Equal(t, items[0].ExternalID, run()[0].ExternalID)
	require.Empty(t, run())
	r.files = nil
	require.Empty(t, run())
	require.Empty(t, cur.ConnectorCursor["files"])
	c.endpoint = "other"
	_, err = c.walk(t.Context(), r, []string{"/"}, f, cur, &collector{})
	require.ErrorIs(t, err, datasource.ErrInvalidConfig)
}

type incompleteTransfer struct{ io.Reader }

func (incompleteTransfer) Close() error { return io.ErrUnexpectedEOF }
func TestRemoteFileCompletion(t *testing.T) {
	_, err := readFile(incompleteTransfer{strings.NewReader("abc")}, 3, 4)
	require.ErrorIs(t, err, errTransfer)
	_, err = readFile(io.NopCloser(strings.NewReader("abc")), -1, 2)
	require.ErrorIs(t, err, errTransfer)
}
