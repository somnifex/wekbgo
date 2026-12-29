package remotefile

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/somnifex/wekbgo/internal/datasource"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/utils"
)

var errListing = errors.New("remote directory unavailable, incomplete or exceeds limit")
var errTransfer = errors.New("remote transfer incomplete or file changed")

func readFile(r io.ReadCloser, size, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	done := r.Close()
	if err != nil || done != nil || int64(len(b)) > limit || len(b) == 0 || size >= 0 && size != int64(len(b)) {
		return nil, errTransfer
	}
	return b, nil
}

type filter struct {
	include, exclude, dirs map[string]bool
	recursive, hidden      bool
}

func filters(m map[string]any) (filter, error) {
	f := filter{recursive: true}
	for _, key := range []string{"recursive", "skip_hidden"} {
		if value, exists := m[key]; exists {
			if _, ok := value.(bool); !ok {
				return f, datasource.ErrInvalidConfig
			}
		}
	}
	if b, ok := m["recursive"].(bool); ok {
		f.recursive = b
	}
	f.hidden, _ = m["skip_hidden"].(bool)
	for k, target := range map[string]*map[string]bool{"include_extensions": &f.include, "exclude_extensions": &f.exclude, "exclude_directories": &f.dirs} {
		*target = map[string]bool{}
		var names []string
		switch v := m[k].(type) {
		case string:
			names = strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == '，' || r == '\n' })
		case []any:
			for _, name := range v {
				s, ok := name.(string)
				if !ok {
					return f, datasource.ErrInvalidConfig
				}
				names = append(names, s)
			}
		case []string:
			names = v
		case nil:
		default:
			return f, datasource.ErrInvalidConfig
		}
		for _, name := range names {
			name = strings.TrimSpace(name)
			if k != "exclude_directories" {
				name = strings.TrimPrefix(strings.ToLower(name), ".")
			}
			if name != "" {
				(*target)[name] = true
			}
		}
	}
	return f, nil
}

func (f filter) allows(e entry) bool {
	name := path.Base(e.name)
	if f.hidden && strings.HasPrefix(name, ".") {
		return false
	}
	if e.dir {
		return !f.dirs[name]
	}
	ext := strings.ToLower(path.Ext(name))
	k := strings.TrimPrefix(ext, ".")
	return utils.IsSupportedImportExtension(ext) && !f.exclude[k] && (len(f.include) == 0 || f.include[k])
}

type collector struct{ items []types.FetchedItem }

func (h *collector) Emit(_ context.Context, i types.FetchedItem) error {
	h.items = append(h.items, i)
	return nil
}

func (*collector) Checkpoint(context.Context, *types.SyncCursor) error { return nil }

func (a connector) FetchAll(ctx context.Context, ds *types.DataSourceConfig, ids []string) ([]types.FetchedItem, error) {
	if ds == nil {
		return nil, datasource.ErrInvalidConfig
	}
	cp := *ds
	cp.ResourceIDs = ids
	items, _, err := a.FetchIncremental(ctx, &cp, nil)
	return items, err
}

func (a connector) FetchIncremental(ctx context.Context, ds *types.DataSourceConfig, old *types.SyncCursor) ([]types.FetchedItem, *types.SyncCursor, error) {
	h := &collector{}
	cur, err := a.FetchStream(ctx, ds, old, h)
	return h.items, cur, err
}

func (a connector) FetchStream(ctx context.Context, ds *types.DataSourceConfig, old *types.SyncCursor, h datasource.StreamHandler) (*types.SyncCursor, error) {
	c, err := parse(a.kind, ds)
	if err != nil {
		return nil, err
	}
	f, err := filters(ds.Settings)
	if err != nil {
		return nil, err
	}
	roots, err := c.roots(ds.ResourceIDs, f.recursive)
	if err != nil {
		return nil, err
	}
	r, err := c.open(ctx)
	if err != nil {
		return nil, err
	}
	defer r.close()
	return c.walk(ctx, r, roots, f, old, h)
}

func (c config) walk(ctx context.Context, r reader, roots []string, f filter, old *types.SyncCursor, h datasource.StreamHandler) (*types.SyncCursor, error) {
	scope := c.scope()
	files := map[string]any{}
	if old != nil && len(old.ConnectorCursor) > 0 {
		if old.ConnectorCursor["scope"] != scope {
			return nil, datasource.ErrInvalidConfig
		}
		if saved, ok := old.ConnectorCursor["files"].(map[string]any); ok {
			for k, v := range saved {
				files[k] = v
			}
		}
	}
	snapshot := func() *types.SyncCursor {
		return &types.SyncCursor{LastSyncTime: time.Now().UTC(), ConnectorCursor: map[string]any{"scope": scope, "files": files}}
	}
	seen := map[string]bool{}
	changes := 0
	limit := utils.GetMaxFileSize()
	emit := func(e entry) error {
		if !f.allows(e) {
			return nil
		}
		id := digest(scope, e.name)
		if seen[id] {
			return nil
		}
		seen[id] = true
		fp := digest(e.tag, e.size, e.modified.UTC())
		if (e.tag != "" || !e.modified.IsZero()) && files[id] == fp {
			datasource.RecordUnchangedItem(h)
			return nil
		}
		name := path.Base(e.name)
		ext := path.Ext(name)
		safe := datasource.SanitizeFileName(strings.TrimSuffix(name, ext)) + ext
		item := types.FetchedItem{ExternalID: c.kind + ":" + id, Title: name, FileName: safe, SourceResourceID: c.id(e), UpdatedAt: e.modified, Metadata: map[string]string{"channel": c.kind, "source_type": c.kind}}
		var err error
		switch {
		case e.size > limit:
			err = errors.New("file exceeds size limit")
		case e.size == 0:
			err = errors.New("empty file")
		default:
			item.Content, err = r.download(ctx, e, limit)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, datasource.ErrInvalidCredentials) {
			return err
		}
		if err != nil {
			item.Content = nil
			item.Metadata["error"] = err.Error()
			item.Metadata["error_reason_code"] = "remote_download_failed"
		} else {
			item.ContentType = http.DetectContentType(item.Content)
		}
		result := h.Emit(ctx, item)
		if result != nil && !errors.Is(result, datasource.ErrItemIngestFailed) {
			return result
		}
		if result == nil && err == nil {
			files[id] = fp
		} else {
			delete(files, id)
		}
		changes++
		if changes%50 == 0 {
			return h.Checkpoint(ctx, snapshot())
		}
		return nil
	}
	var stack []string
	for _, root := range roots {
		e, err := r.stat(ctx, root)
		if err != nil {
			return nil, err
		}
		if e.dir {
			stack = append(stack, root)
		} else if err := emit(e); err != nil {
			return nil, err
		}
	}
	count := 0
	for len(stack) > 0 {
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if strings.Count(dir, "/") > 256 {
			return nil, errListing
		}
		cursor := ""
		tokens := map[string]bool{}
		for {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			entries, next, err := r.list(ctx, dir, cursor, 1000)
			if err != nil {
				return nil, err
			}
			count += len(entries)
			if count > 1000000 || tokens[next] {
				return nil, errListing
			}
			for _, e := range entries {
				if c.parent(e.name) != dir || e.name == dir {
					return nil, errListing
				}
				if e.dir {
					if f.recursive && f.allows(e) {
						stack = append(stack, e.name)
					}
				} else if err := emit(e); err != nil {
					return nil, err
				}
			}
			if next == "" {
				break
			}
			tokens[next] = true
			cursor = next
		}
	}
	// Only prune stale fingerprints after a complete scan. Never emit deletion events.
	for id := range files {
		if !seen[id] {
			delete(files, id)
		}
	}
	return snapshot(), nil
}
