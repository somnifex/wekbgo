package remotefile

import (
	"context"

	"github.com/somnifex/wekbgo/internal/datasource/webdavclient"
)

type davReader struct{ client *webdavclient.Client }

func newDAV(c config) reader {
	return davReader{webdavclient.New(c.endpoint, c.user, c.password, false)}
}

func (r davReader) close() { r.client.Close() }

func fromDAV(x webdavclient.Entry) entry { return entry{x.Path, x.IsDir, x.Size, x.ModifiedAt, x.ETag} }

func (r davReader) stat(ctx context.Context, p string) (entry, error) {
	xs, err := r.client.Propfind(ctx, p, 0)
	if err != nil {
		return entry{}, err
	}
	return fromDAV(xs[0]), nil
}

func (r davReader) list(ctx context.Context, p, _ string, _ int) ([]entry, string, error) {
	xs, err := r.client.Propfind(ctx, p, 1)
	if err != nil {
		return nil, "", err
	}
	var entries []entry
	for _, x := range xs {
		if x.Path != p {
			entries = append(entries, fromDAV(x))
		}
	}
	return entries, "", nil
}

func (r davReader) download(ctx context.Context, e entry, limit int64) ([]byte, error) {
	return r.client.Download(ctx, webdavclient.Entry{Path: e.name, ETag: e.tag, Size: e.size, ModifiedAt: e.modified}, limit)
}
