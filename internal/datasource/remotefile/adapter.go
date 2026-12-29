package remotefile

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/somnifex/wekbgo/internal/datasource"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/utils"
)

type entry struct {
	name     string
	dir      bool
	size     int64
	modified time.Time
	tag      string
}

// A read completes only after the protocol confirms delivery (including FTP's final response).
type reader interface {
	stat(context.Context, string) (entry, error)
	list(context.Context, string, string, int) ([]entry, string, error)
	download(context.Context, entry, int64) ([]byte, error)
	close()
}

type connector struct{ kind string }

func Connectors() []datasource.Connector {
	return []datasource.Connector{
		connector{types.ConnectorTypeWebDAV},
		connector{types.ConnectorTypeS3Source},
		connector{types.ConnectorTypeSFTP},
		connector{types.ConnectorTypeFTP},
	}
}

func (a connector) Type() string { return a.kind }

func (a connector) IsolatesItemIngestFailures() bool { return true }

func (c config) open(ctx context.Context) (reader, error) {
	switch c.kind {
	case types.ConnectorTypeWebDAV:
		return newDAV(c), nil
	case types.ConnectorTypeS3Source:
		return newS3(c), nil
	case types.ConnectorTypeSFTP:
		return newSFTP(ctx, c)
	default:
		return newFTP(ctx, c)
	}
}

func (c config) id(e entry) string {
	if e.name == "/" || c.kind != types.ConnectorTypeS3Source {
		return e.name
	}
	prefix := "object:"
	if e.dir {
		prefix = "prefix:"
	}
	return prefix + base64.RawURLEncoding.EncodeToString([]byte(e.name[1:]))
}

func (c config) decode(id string) (string, error) {
	if id == "/" {
		return id, nil
	}
	if c.kind != types.ConnectorTypeS3Source {
		if validPath(id) {
			return id, nil
		}
		return "", datasource.ErrInvalidConfig
	}
	kind, b, _ := strings.Cut(id, ":")
	raw, err := base64.RawURLEncoding.DecodeString(b)
	p := string(raw)
	if err != nil || len(raw) == 0 || len(raw)+len(c.prefix) > 1024 || base64.RawURLEncoding.EncodeToString(raw) != b || !utf8.Valid(raw) || !safeKey(p) || (kind != "object" && kind != "prefix") || strings.HasSuffix(p, "/") != (kind == "prefix") {
		return "", datasource.ErrInvalidConfig
	}
	return "/" + p, nil
}

func (c config) parent(p string) string {
	if c.kind != types.ConnectorTypeS3Source {
		return path.Dir(p)
	}
	return p[:strings.LastIndex(strings.TrimSuffix(p, "/"), "/")+1]
}

func (c config) roots(ids []string, recursive bool) ([]string, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: select a file or directory", datasource.ErrInvalidConfig)
	}
	set := map[string]bool{}
	for _, id := range ids {
		p, err := c.decode(id)
		if err != nil {
			return nil, err
		}
		set[p] = true
	}
	var roots []string
	for p := range set {
		covered := false
		for ancestor := p; recursive && ancestor != "/"; {
			ancestor = c.parent(ancestor)
			if set[ancestor] {
				covered = true
				break
			}
		}
		if !covered {
			roots = append(roots, p)
		}
	}
	sort.Strings(roots)
	return roots, nil
}

func (a connector) ValidateCredentials(ctx context.Context, ds *types.DataSourceConfig) error {
	c, err := parse(a.kind, ds)
	if err != nil {
		return err
	}
	r, err := c.open(ctx)
	if err != nil {
		return err
	}
	defer r.close()
	if c.kind == types.ConnectorTypeFTP || c.kind == types.ConnectorTypeSFTP || c.kind == types.ConnectorTypeWebDAV {
		_, _, err := r.list(ctx, "/", "", 1)
		return err
	}
	e, err := r.stat(ctx, "/")
	if err != nil {
		return err
	}
	if !e.dir {
		return datasource.ErrInvalidConfig
	}
	return nil
}

func (a connector) Validate(ctx context.Context, ds *types.DataSourceConfig) error {
	c, err := parse(a.kind, ds)
	if err != nil {
		return err
	}
	if _, err = c.roots(ds.ResourceIDs, true); err != nil {
		return err
	}
	if _, err = filters(ds.Settings); err != nil {
		return err
	}
	return a.ValidateCredentials(ctx, ds)
}

func (a connector) ResolveResourceAncestors(_ context.Context, ds *types.DataSourceConfig, ids []string) ([]string, error) {
	c, err := parse(a.kind, ds)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		p, err := c.decode(id)
		if err != nil {
			return nil, err
		}
		for p != "/" {
			p = c.parent(p)
			if !seen[p] {
				out = append(out, c.id(entry{name: p, dir: true}))
				seen[p] = true
			}
		}
	}
	return out, nil
}

func (a connector) ListResources(ctx context.Context, ds *types.DataSourceConfig, parent string) ([]types.Resource, error) {
	page, err := a.ListResourcesPage(ctx, ds, parent, "", "", 100000)
	if err != nil {
		return nil, err
	}
	if page.NextCursor != "" {
		return nil, errors.New("use paged directory listing")
	}
	return page.Resources, nil
}

func (a connector) ListResourcesPage(ctx context.Context, ds *types.DataSourceConfig, parent, cursor, query string, limit int) (*types.ResourcePage, error) {
	c, err := parse(a.kind, ds)
	if err != nil {
		return nil, err
	}
	if query != "" || limit < 1 {
		return nil, datasource.ErrInvalidConfig
	}
	if parent == "" {
		return &types.ResourcePage{Resources: []types.Resource{{Name: "/", Type: "directory", ExternalID: "/", HasChildren: true}}}, nil
	}
	p, err := c.decode(parent)
	if err != nil {
		return nil, err
	}
	r, err := c.open(ctx)
	if err != nil {
		return nil, err
	}
	defer r.close()
	var entries []entry
	var next string
	if c.kind == types.ConnectorTypeS3Source {
		entries, next, err = r.list(ctx, p, cursor, min(limit, 1000))
	} else {
		if c.kind == types.ConnectorTypeFTP && p != "/" {
			dir, statErr := r.stat(ctx, p)
			if statErr != nil || !dir.dir {
				return nil, errListing
			}
		}
		entries, _, err = r.list(ctx, p, "", 100000)
	}
	if err != nil {
		return nil, err
	}
	out := &types.ResourcePage{Resources: []types.Resource{}, NextCursor: next}
	for _, e := range entries {
		if e.name == p || c.parent(e.name) != p {
			return nil, errListing
		}
		kind := "file"
		if e.dir {
			kind = "directory"
		} else if !utils.IsSupportedImportExtension(path.Ext(e.name)) {
			continue
		}
		name := path.Base(e.name)
		if a.kind == types.ConnectorTypeS3Source {
			name = strings.TrimSuffix(strings.TrimPrefix(e.name, p), "/")
			if name == "" {
				name = "/"
			}
		}
		out.Resources = append(out.Resources, types.Resource{ExternalID: c.id(e), ParentID: parent, Name: name, Type: kind, HasChildren: e.dir, ModifiedAt: e.modified})
	}
	if c.kind != types.ConnectorTypeS3Source {
		sort.Slice(out.Resources, func(i, j int) bool { return out.Resources[i].ExternalID < out.Resources[j].ExternalID })
		start := 0
		if cursor != "" {
			start = sort.Search(len(out.Resources), func(i int) bool { return out.Resources[i].ExternalID > cursor })
		}
		out.Resources = out.Resources[start:]
		if len(out.Resources) > limit {
			out.Resources = out.Resources[:limit]
			out.NextCursor = out.Resources[limit-1].ExternalID
		}
	}
	return out, nil
}
