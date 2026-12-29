package remotefile

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jlaffaye/ftp"
	"github.com/somnifex/wekbgo/internal/datasource"
	"github.com/somnifex/wekbgo/internal/utils"
	"golang.org/x/text/encoding/simplifiedchinese"
)

type ftpReader struct {
	conn   net.Conn
	server *ftp.ServerConn
	root   string
	gbk    bool
}

func newFTP(ctx context.Context, c config) (reader, error) {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: c.host, ClientSessionCache: tls.NewLRUClientSessionCache(4)}
	return connectFTP(ctx, c, tlsCfg)
}

func connectFTP(ctx context.Context, c config, tlsCfg *tls.Config) (reader, error) {
	r := &ftpReader{root: c.root, gbk: c.encoding == "gbk"}
	// The custom dialer owns both sockets. Explicit TLS upgrades the control socket in the library.
	dialFTP := func(_ string, addr string) (net.Conn, error) {
		control := r.conn == nil
		var conn net.Conn
		var err error
		if control {
			conn, err = dial(ctx, addr)
			r.conn = conn
		} else {
			host, port, splitErr := net.SplitHostPort(addr)
			n, _ := strconv.Atoi(port)
			if splitErr != nil || n < 1024 || n > 65535 || !net.ParseIP(host).Equal(r.conn.RemoteAddr().(*net.TCPAddr).IP) {
				return nil, errConnect
			}
			// Pin passive connections to the already approved control peer, never to a server-supplied host.
			d := net.Dialer{Timeout: utils.OutboundDialTimeout()}
			raw, e := d.DialContext(ctx, "tcp", addr)
			if e != nil {
				return nil, errConnect
			}
			raw.SetDeadline(time.Now().Add(120 * time.Second))
			conn = &sessionConn{raw, context.AfterFunc(ctx, func() { raw.Close() })}
		}
		if err != nil {
			return nil, err
		}
		if c.mode == "ftps_implicit" || !control && c.mode == "ftps_explicit" {
			conn = tls.Client(conn, tlsCfg)
		}
		return conn, nil
	}
	opts := []ftp.DialOption{ftp.DialWithDialFunc(dialFTP), ftp.DialWithDisabledUTF8(r.gbk), ftp.DialWithShutTimeout(15 * time.Second)}
	switch c.mode {
	case "ftps_explicit":
		opts = append(opts, ftp.DialWithExplicitTLS(tlsCfg))
	case "ftps_implicit":
		opts = append(opts, ftp.DialWithTLS(tlsCfg))
	}
	var err error
	r.server, err = ftp.Dial(net.JoinHostPort(c.host, c.port), opts...)
	if err != nil {
		if r.conn != nil {
			r.conn.Close()
		}
		return nil, errors.New("FTP connection or TLS negotiation failed; check address, allowlist and certificate")
	}
	if err := r.server.Login(c.user, c.password); err != nil {
		r.close()
		return nil, datasource.ErrInvalidCredentials
	}
	return r, nil
}

func (r *ftpReader) close() {
	r.conn.SetDeadline(time.Now().Add(time.Second))
	r.server.Quit()
	r.conn.Close()
}

func (r *ftpReader) remote(p string) (string, error) {
	if !validPath(p) {
		return "", errListing
	}
	s := path.Join(r.root, p)
	if r.gbk {
		return simplifiedchinese.GBK.NewEncoder().String(s)
	}
	return s, nil
}

func (r *ftpReader) stat(ctx context.Context, p string) (entry, error) {
	if p == "/" {
		s, err := r.remote(p)
		if err != nil || r.server.ChangeDir(s) != nil {
			return entry{}, errListing
		}
		return entry{name: p, dir: true}, nil
	}
	// LIST-only servers have no reliable single-entry operation. Walk the selected path without following links.
	var current entry
	parent := "/"
	for _, name := range strings.Split(p[1:], "/") {
		entries, _, err := r.list(ctx, parent, "", 0)
		if err != nil {
			return entry{}, err
		}
		parent = path.Join(parent, name)
		found := false
		for _, e := range entries {
			if e.name == parent {
				current = e
				found = true
				break
			}
		}
		if !found {
			return entry{}, errListing
		}
	}
	return current, nil
}

func (r *ftpReader) list(ctx context.Context, p, _ string, _ int) ([]entry, string, error) {
	target, err := r.remote(p)
	if err != nil {
		return nil, "", errListing
	}
	r.conn.SetDeadline(time.Now().Add(120 * time.Second))
	xs, err := r.server.List(target)
	if err != nil || len(xs) > 100000 {
		return nil, "", errListing
	}
	var out []entry
	for _, x := range xs {
		if x.Type != ftp.EntryTypeFile && x.Type != ftp.EntryTypeFolder || x.Name == "." || x.Name == ".." {
			continue
		}
		name := x.Name
		if r.gbk {
			name, err = simplifiedchinese.GBK.NewDecoder().String(name)
			if err != nil {
				return nil, "", errListing
			}
			back, e := simplifiedchinese.GBK.NewEncoder().String(name)
			if e != nil || back != x.Name {
				return nil, "", errListing
			}
		}
		if !utf8.ValidString(name) || name == "" || strings.Contains(name, "/") || !validPath("/"+name) {
			return nil, "", errListing
		}
		e := entry{path.Join(p, name), x.Type == ftp.EntryTypeFolder, int64(x.Size), x.Time, ""}
		if !r.server.IsTimePreciseInList() && !e.dir {
			e.modified = time.Time{}
			if r.server.IsGetTimeSupported() {
				s, _ := r.remote(e.name)
				e.modified, _ = r.server.GetTime(s)
			}
		}
		out = append(out, e)
	}
	return out, "", nil
}

func (r *ftpReader) download(ctx context.Context, e entry, limit int64) ([]byte, error) {
	target, err := r.remote(e.name)
	if err != nil {
		return nil, errTransfer
	}
	r.conn.SetDeadline(time.Now().Add(120 * time.Second))
	file, err := r.server.Retr(target)
	if err != nil {
		return nil, errTransfer
	}
	data, err := readFile(file, e.size, limit)
	if err != nil {
		return nil, err
	}
	if r.server.IsGetTimeSupported() && !e.modified.IsZero() {
		t, err := r.server.GetTime(target)
		if err != nil || !t.Equal(e.modified) {
			return nil, errTransfer
		}
	}
	return data, nil
}
