package webdavclient

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/somnifex/wekbgo/internal/datasource"
	"github.com/somnifex/wekbgo/internal/utils"
)

const (
	ListingLimit      = int64(32 << 20)
	maxListingEntries = 100000
	downloadTimeout   = 120 * time.Second
	propfindBody      = `<d:propfind xmlns:d="DAV:" xmlns:oc="http://owncloud.org/ns"><d:prop>` +
		`<d:resourcetype/><d:getetag/><d:getlastmodified/><d:getcontentlength/><oc:fileid/>` +
		`</d:prop></d:propfind>`
)

var (
	ErrInvalidResponse = errors.New("webdav returned an invalid or incomplete WebDAV response")
	ErrSSRFBlocked     = errors.New("webdav request blocked by SSRF policy")
	ErrTooLarge        = errors.New("webdav file exceeds the size limit")
	ErrEmptyFile       = errors.New("webdav file is empty")
	ErrSourceChanged   = errors.New("webdav file changed while being fetched")
)

type Client struct {
	strict                        bool
	base                          *url.URL
	davPrefix, username, password string
	http                          *http.Client
}

func New(baseURL, username, password string, strict bool) *Client {
	u, _ := url.Parse(baseURL)
	policy := utils.DefaultSSRFSafeHTTPClientConfig()
	policy.Timeout = downloadTimeout
	// Basic credentials must never follow redirects to another origin, even
	// when that origin is explicitly allowed by the shared SSRF whitelist.
	policy.SameOriginRedirectsOnly = true
	client := utils.NewSSRFSafeHTTPClient(policy)
	check := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := check(req, via); err != nil {
			return err
		}
		if len(via) == 0 || strings.TrimSuffix(req.URL.Path, "/") != strings.TrimSuffix(via[0].URL.Path, "/") || req.Method != via[0].Method {
			return http.ErrUseLastResponse
		}
		return nil
	}
	return &Client{strict: strict,
		base: u, davPrefix: strings.TrimSuffix(u.Path, "/"),
		username: username, password: password, http: client,
	}
}

// httpError exposes only an operation and status. Response bodies and URL
// errors can contain credentials and must never reach sync logs or the API.
type httpError struct {
	method string
	status int
}

func (e *httpError) Error() string { return fmt.Sprintf("WebDAV %s: HTTP %d", e.method, e.status) }
func (e *httpError) Unwrap() error {
	if e.status == http.StatusUnauthorized {
		return datasource.ErrInvalidCredentials
	}
	return datasource.ErrFetchFailed
}

func StatusOf(err error) int {
	var e *httpError
	if errors.As(err, &e) {
		return e.status
	}
	return 0
}

func InvalidResponse() error {
	return fmt.Errorf("%w: %w", datasource.ErrFetchFailed, ErrInvalidResponse)
}

func (c *Client) request(ctx context.Context, method, p string, depth int, version Entry) (*http.Response, error) {
	normalized, err := NormalizePath(p)
	if err != nil {
		return nil, err
	}
	u := *c.base
	u.Path, u.RawPath = c.davPrefix+normalized, ""
	if method == "PROPFIND" && (depth < 0 || depth > 1) {
		return nil, fmt.Errorf("%w: PROPFIND depth must be 0 or 1", datasource.ErrInvalidConfig)
	}
	var body io.Reader
	if method == "PROPFIND" {
		body = strings.NewReader(propfindBody)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, InvalidResponse()
	}
	req.SetBasicAuth(c.username, c.password)
	req.Header.Set("User-Agent", "WeKBGo-WebDAV-Connector/1.0")
	if method == "PROPFIND" {
		req.Header.Set("Depth", strconv.Itoa(depth))
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	} else if version.ETag != "" && !strings.HasPrefix(version.ETag, "W/") {
		req.Header.Set("If-Match", version.ETag)
	} else if !version.ModifiedAt.IsZero() {
		req.Header.Set("If-Unmodified-Since", version.ModifiedAt.UTC().Format(http.TimeFormat))
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, utils.ErrSSRFRedirectBlocked) {
			return nil, fmt.Errorf("%w: %w", datasource.ErrFetchFailed, ErrSSRFBlocked)
		}
		return nil, fmt.Errorf("%w: WebDAV %s request failed", datasource.ErrFetchFailed, method)
	}
	return resp, nil
}

type davProperties struct {
	Resource *struct {
		Collection *struct{} `xml:"DAV: collection"`
	} `xml:"DAV: resourcetype"`
	ETag     *string `xml:"DAV: getetag"`
	Modified *string `xml:"DAV: getlastmodified"`
	Size     *string `xml:"DAV: getcontentlength"`
	FileID   *string `xml:"http://owncloud.org/ns fileid"`
}

type davResponse struct {
	Href      string `xml:"DAV: href"`
	Status    string `xml:"DAV: status"`
	Propstats []struct {
		Status string        `xml:"DAV: status"`
		Prop   davProperties `xml:"DAV: prop"`
	} `xml:"DAV: propstat"`
}

func (c *Client) Propfind(ctx context.Context, p string, depth int) ([]Entry, error) {
	resp, err := c.request(ctx, "PROPFIND", p, depth, Entry{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusMultiStatus {
		return nil, &httpError{method: "PROPFIND", status: resp.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, ListingLimit+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, InvalidResponse()
	}
	if int64(len(body)) > ListingLimit {
		return nil, InvalidResponse()
	}
	return c.ParseListing(body, p, depth, maxListingEntries)
}

// WebDAV PROPFIND has no standard pagination. Read a complete, bounded level
// and reject truncation, partial statuses and duplicate/out-of-scope hrefs.
func (c *Client) ParseListing(body []byte, p string, depth, limit int) ([]Entry, error) {
	var multi struct {
		XMLName   xml.Name      `xml:"DAV: multistatus"`
		Responses []davResponse `xml:"DAV: response"`
	}
	d := xml.NewDecoder(bytes.NewReader(body))
	if err := d.Decode(&multi); err != nil || len(multi.Responses) == 0 || len(multi.Responses) > limit {
		return nil, InvalidResponse()
	}
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, InvalidResponse()
		}
		if data, ok := token.(xml.CharData); !ok || strings.TrimSpace(string(data)) != "" {
			return nil, InvalidResponse()
		}
	}
	seen := make(map[string]bool, len(multi.Responses))
	out := make([]Entry, 0, len(multi.Responses))
	for _, response := range multi.Responses {
		e, err := c.parseEntry(response)
		if err != nil || seen[e.Path] || (e.Path != p && (depth == 0 || path.Dir(e.Path) != p)) {
			return nil, InvalidResponse()
		}
		seen[e.Path] = true
		out = append(out, e)
	}
	if !seen[p] {
		return nil, InvalidResponse()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (c *Client) parseEntry(response davResponse) (Entry, error) {
	u, err := url.Parse(response.Href)
	if err == nil && u.Path == c.davPrefix && !c.strict {
		u.Path += "/"
	}
	if err != nil || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(u.Host != "" && (!strings.EqualFold(u.Host, c.base.Host) || !strings.EqualFold(u.Scheme, c.base.Scheme))) ||
		!strings.HasPrefix(u.Path, c.davPrefix+"/") {
		return Entry{}, InvalidResponse()
	}
	escaped := strings.ToLower(u.EscapedPath())
	if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") {
		return Entry{}, InvalidResponse()
	}
	p, err := NormalizePath(strings.TrimPrefix(u.Path, c.davPrefix))
	if err != nil || (response.Status != "" && !statusOK(response.Status)) {
		return Entry{}, InvalidResponse()
	}
	var props davProperties
	for _, stat := range response.Propstats {
		if !statusOK(stat.Status) {
			continue // Optional properties may be unsupported (404).
		}
		if stat.Prop.Resource != nil {
			props.Resource = stat.Prop.Resource
		}
		for _, pair := range [][2]**string{
			{&props.ETag, &stat.Prop.ETag},
			{&props.Modified, &stat.Prop.Modified},
			{&props.Size, &stat.Prop.Size},
			{&props.FileID, &stat.Prop.FileID},
		} {
			if *pair[1] != nil {
				if *pair[0] != nil && **pair[0] != **pair[1] {
					return Entry{}, InvalidResponse()
				}
				*pair[0] = *pair[1]
			}
		}
	}
	if props.Resource == nil {
		return Entry{}, InvalidResponse()
	}
	e := Entry{Path: p, IsDir: props.Resource.Collection != nil}
	if props.ETag != nil {
		e.ETag = strings.TrimSpace(*props.ETag)
		// Some DAV servers return a bare opaque tag in XML but quote it on GET.
		if !c.strict && e.ETag != "" && !strings.ContainsAny(e.ETag, "\" \t") && !strings.HasPrefix(e.ETag, "W/") {
			e.ETag = "\"" + e.ETag + "\""
		}
	}
	if strings.ContainsAny(e.ETag, "\r\n") {
		return Entry{}, InvalidResponse()
	}
	if props.FileID != nil {
		e.FileID = *props.FileID
	}
	if props.Modified != nil && *props.Modified != "" {
		e.ModifiedAt, err = http.ParseTime(*props.Modified)
		if err != nil {
			return Entry{}, InvalidResponse()
		}
	}
	if !e.IsDir {
		if !c.strict && props.Size == nil {
			e.Size = -1
			return e, nil
		}
		if props.Size == nil || (c.strict && e.ETag == "" && e.ModifiedAt.IsZero()) {
			return Entry{}, InvalidResponse()
		}
		e.Size, err = strconv.ParseInt(*props.Size, 10, 64)
		if err != nil || e.Size < 0 {
			return Entry{}, InvalidResponse()
		}
	}
	return e, nil
}

func statusOK(status string) bool {
	fields := strings.Fields(status)
	return len(fields) >= 2 && strings.HasPrefix(fields[0], "HTTP/") && fields[1] == "200"
}

// Download buffers only one file, reads at most limit+1 bytes and rejects a
// partial or changing representation instead of ingesting truncated content.
func (c *Client) Download(ctx context.Context, e Entry, limit int64) ([]byte, error) {
	if e.Size > limit {
		return nil, ErrTooLarge
	}
	resp, err := c.request(ctx, http.MethodGet, e.Path, 0, e)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusPreconditionFailed {
		return nil, ErrSourceChanged
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &httpError{method: http.MethodGet, status: resp.StatusCode}
	}
	if resp.ContentLength > limit {
		return nil, ErrTooLarge
	}
	if tag := resp.Header.Get("ETag"); e.ETag != "" && tag != "" && tag != e.ETag {
		return nil, ErrSourceChanged
	}
	if modified := resp.Header.Get("Last-Modified"); !e.ModifiedAt.IsZero() && modified != "" {
		t, err := http.ParseTime(modified)
		if err != nil || !t.Equal(e.ModifiedAt) {
			return nil, ErrSourceChanged
		}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: WebDAV download interrupted", datasource.ErrFetchFailed)
	}
	switch {
	case int64(len(body)) > limit:
		return nil, ErrTooLarge
	case len(body) == 0:
		return nil, ErrEmptyFile
	case e.Size >= 0 && int64(len(body)) != e.Size:
		return nil, ErrSourceChanged
	}
	// Some proxies omit GET validators, and weak ETags cannot enforce If-Match.
	// Confirm the full fingerprint again before acknowledging this version.
	if strings.HasPrefix(e.ETag, "W/") || (e.ETag != "" && resp.Header.Get("ETag") == "") ||
		(!e.ModifiedAt.IsZero() && resp.Header.Get("Last-Modified") == "") {
		current, err := c.Propfind(ctx, e.Path, 0)
		if err != nil {
			return nil, err
		}
		if current[0].IsDir || current[0].ETag != e.ETag || !current[0].ModifiedAt.Equal(e.ModifiedAt) || current[0].Size != e.Size || c.strict && current[0].FileID != e.FileID {
			return nil, ErrSourceChanged
		}
	}
	return body, nil
}

func (c *Client) Close() { c.http.CloseIdleConnections() }
func NormalizePath(p string) (string, error) {
	if !strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || strings.ContainsFunc(p, unicode.IsControl) {
		return "", fmt.Errorf("%w: Nextcloud paths must be absolute and contain no control characters or backslashes",
			datasource.ErrInvalidConfig)
	}
	var segments []string
	for _, segment := range strings.Split(p, "/") {
		if segment == "." || segment == ".." {
			return "", fmt.Errorf("%w: Nextcloud paths must not contain dot segments", datasource.ErrInvalidConfig)
		}
		if segment != "" {
			segments = append(segments, segment)
		}
	}
	return "/" + strings.Join(segments, "/"), nil
}

type Entry struct {
	Path, FileID, ETag string
	ModifiedAt         time.Time
	Size               int64
	IsDir              bool
}
