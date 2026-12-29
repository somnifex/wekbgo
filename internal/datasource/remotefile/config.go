// Package remotefile imports remote content. Readers never own or register the source files.
package remotefile

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode"

	"github.com/somnifex/wekbgo/internal/datasource"
	"github.com/somnifex/wekbgo/internal/types"
)

type config struct {
	kind, host, port, user, password, root, mode, encoding, key, passphrase, pin string
	endpoint, bucket, region, prefix, style, token                               string
}

func digest(v ...any) string {
	b, _ := json.Marshal(v)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func validPath(p string) bool {
	return strings.HasPrefix(p, "/") && path.Clean(p) == p && !strings.Contains(p, "\\") && !strings.ContainsFunc(p, unicode.IsControl)
}

// Preserve S3 key bytes, including repeated slashes. Reject segments that
// an HTTP intermediary could interpret as directory traversal.
func safeKey(key string) bool {
	for _, part := range strings.Split(key, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	return !strings.ContainsFunc(key, unicode.IsControl) && !strings.Contains(key, "\\")
}

func parse(kind string, ds *types.DataSourceConfig) (config, error) {
	var c config
	bad := datasource.ErrInvalidConfig
	if ds == nil {
		return c, bad
	}
	get := func(k string) string { s, _ := ds.Credentials[k].(string); return s }
	c.kind = kind
	c.user = get("username")
	c.password = get("password")
	c.root = strings.TrimSuffix(get("root_path"), "/")
	if c.root == "" {
		c.root = "/"
	}
	for _, v := range []string{c.user, c.password, get("host"), get("root_path")} {
		if strings.ContainsFunc(v, unicode.IsControl) {
			return c, bad
		}
	}
	if kind != types.ConnectorTypeS3Source && (c.user == "" || !validPath(c.root)) {
		return c, bad
	}
	switch kind {
	case types.ConnectorTypeWebDAV, types.ConnectorTypeS3Source:
		raw := get("endpoint")
		if kind == types.ConnectorTypeWebDAV {
			raw = get("base_url")
			if c.password == "" || strings.Contains(c.user, ":") {
				return c, bad
			}
		}
		if raw != "" || kind == types.ConnectorTypeWebDAV {
			u, err := url.Parse(raw)
			if err != nil || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
				return c, bad
			}
			u.Host = strings.ToLower(u.Host)
			u.Path = strings.TrimSuffix(u.Path, "/")
			u.RawPath = ""
			if u.Path != "" && (!validPath(u.Path) || kind == types.ConnectorTypeS3Source) {
				return c, bad
			}
			c.endpoint = u.String()
			if err := datasource.ValidateConnectorBaseURL(c.endpoint); err != nil {
				return c, fmt.Errorf("%w: endpoint blocked by network policy", bad)
			}
		}
		if kind == types.ConnectorTypeS3Source {
			c.user = get("access_key_id")
			c.password = get("secret_access_key")
			c.token = get("session_token")
			c.bucket = get("bucket")
			c.region = get("region")
			c.prefix = get("prefix")
			c.style = get("addressing_style")
			if c.user == "" || c.password == "" || c.bucket == "" || c.region == "" || strings.ContainsAny(c.bucket+c.region, "/:?#@ ") || strings.ContainsFunc(c.bucket+c.region+c.prefix, unicode.IsControl) || len(c.prefix) > 1024 {
				return c, bad
			}
			if c.prefix != "" && !strings.HasSuffix(c.prefix, "/") {
				c.prefix += "/"
			}
			if !safeKey(c.prefix) || len(c.prefix) >= 1024 {
				return c, bad
			}
			switch c.style {
			case "", "auto", "path", "virtual":
			default:
				return c, bad
			}
		}
	case types.ConnectorTypeSFTP, types.ConnectorTypeFTP:
		c.host = strings.ToLower(get("host"))
		c.port = fmt.Sprint(ds.Credentials["port"])
		c.mode = get("mode")
		c.encoding = get("encoding")
		if c.host == "" || strings.ContainsAny(c.host, "/\\ @?#") || strings.Contains(c.host, ":") && net.ParseIP(c.host) == nil {
			return c, bad
		}
		if c.port == "<nil>" || c.port == "" {
			c.port = "21"
			if kind == types.ConnectorTypeSFTP {
				c.port = "22"
			} else if c.mode == "ftps_implicit" {
				c.port = "990"
			}
		}
		n, err := strconv.Atoi(c.port)
		if err != nil || n < 1 || n > 65535 {
			return c, bad
		}
		c.port = strconv.Itoa(n)
		if kind == types.ConnectorTypeSFTP {
			c.pin = get("host_key_fingerprint")
			c.key = get("private_key")
			c.passphrase = get("passphrase")
			c.mode = ""
			c.encoding = ""
			if !strings.HasPrefix(c.pin, "SHA256:") {
				return c, fmt.Errorf("%w: SSH host fingerprint required", bad)
			}
			switch get("auth_type") {
			case "private_key":
				if c.key == "" {
					return c, bad
				}
			case "password":
				if c.password == "" {
					return c, bad
				}
				c.key = ""
			default:
				return c, bad
			}
		} else {
			if c.password == "" {
				return c, bad
			}
			switch c.mode {
			case "ftp", "ftps_explicit", "ftps_implicit":
			default:
				return c, bad
			}
			switch c.encoding {
			case "":
				c.encoding = "utf-8"
			case "gbk", "utf-8":
			default:
				return c, bad
			}
		}
	default:
		return c, bad
	}
	return c, nil
}

func (c config) scope() string {
	user := c.user
	if c.kind == types.ConnectorTypeS3Source {
		user = ""
	}
	return digest(c.kind, c.endpoint, c.bucket, c.region, c.prefix, c.host, c.port, user, c.root, c.mode, c.encoding)
}

// Identity excludes rotatable secrets. Only the application layer knows the destination.
func Identity(kind string, ds *types.DataSourceConfig) (scope, endpoint, bucket string, err error) {
	c, err := parse(kind, ds)
	if err != nil {
		return "", "", "", err
	}
	return c.scope(), c.endpoint, c.bucket, nil
}
