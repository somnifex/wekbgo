package remotefile

import (
	"context"
	"errors"
	"net"
	"os"
	"path"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"github.com/somnifex/wekbgo/internal/datasource"
	"github.com/somnifex/wekbgo/internal/utils"
	"golang.org/x/crypto/ssh"
)

var errConnect = errors.New("remote connection failed: check address, port and outbound allowlist")
var errPin = errors.New("SSH host key fingerprint mismatch")

// Closing the underlying socket interrupts a blocked handshake, listing or read.
type sessionConn struct {
	net.Conn
	stop func() bool
}

func (c *sessionConn) Close() error { c.stop(); return c.Conn.Close() }

func dial(ctx context.Context, addr string) (net.Conn, error) {
	conn, err := utils.SSRFSafeDialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, errConnect
	}
	conn.SetDeadline(time.Now().Add(30 * time.Second))
	return &sessionConn{conn, context.AfterFunc(ctx, func() { conn.Close() })}, nil
}

type sshReader struct {
	conn net.Conn
	ssh  *ssh.Client
	fs   *sftp.Client
	root string
}

func newSFTP(ctx context.Context, c config) (reader, error) {
	auth := ssh.Password(c.password)
	if c.key != "" {
		var key ssh.Signer
		var err error
		if c.passphrase != "" {
			key, err = ssh.ParsePrivateKeyWithPassphrase([]byte(c.key), []byte(c.passphrase))
		} else {
			key, err = ssh.ParsePrivateKey([]byte(c.key))
		}
		if err != nil {
			return nil, errors.New("invalid SSH private key or passphrase")
		}
		auth = ssh.PublicKeys(key)
	}
	addr := net.JoinHostPort(c.host, c.port)
	conn, err := dial(ctx, addr)
	if err != nil {
		return nil, err
	}
	cfg := &ssh.ClientConfig{User: c.user, Auth: []ssh.AuthMethod{auth}, HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
		if ssh.FingerprintSHA256(k) != c.pin {
			return errPin
		}
		return nil
	}}
	raw, ch, req, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		conn.Close()
		if errors.Is(err, errPin) {
			return nil, errPin
		}
		return nil, datasource.ErrInvalidCredentials
	}
	client := ssh.NewClient(raw, ch, req)
	fs, err := sftp.NewClient(client)
	if err != nil {
		client.Close()
		return nil, errConnect
	}
	root, err := fs.RealPath(c.root)
	if err != nil || !validPath(root) {
		fs.Close()
		client.Close()
		return nil, errListing
	}
	return &sshReader{conn, client, fs, root}, nil
}

func (r *sshReader) close() { r.conn.Close(); r.fs.Close(); r.ssh.Close() }

func sshEntry(p string, fi os.FileInfo) entry {
	return entry{p, fi.IsDir(), fi.Size(), fi.ModTime(), ""}
}

func (r *sshReader) stat(ctx context.Context, p string) (entry, error) {
	if !validPath(p) {
		return entry{}, errListing
	}
	r.conn.SetDeadline(time.Now().Add(120 * time.Second))
	target := path.Join(r.root, p)
	actual, err := r.fs.RealPath(target)
	if err != nil || actual != target {
		return entry{}, errListing
	}
	fi, err := r.fs.Lstat(target)
	if err != nil || !fi.IsDir() && !fi.Mode().IsRegular() {
		return entry{}, errListing
	}
	return sshEntry(p, fi), nil
}

func (r *sshReader) list(ctx context.Context, p, _ string, _ int) ([]entry, string, error) {
	dir, err := r.stat(ctx, p)
	if err != nil || !dir.dir {
		return nil, "", errListing
	}
	fis, err := r.fs.ReadDirContext(ctx, path.Join(r.root, p))
	if err != nil || len(fis) > 100000 {
		return nil, "", errListing
	}
	var out []entry
	for _, fi := range fis {
		if !fi.IsDir() && !fi.Mode().IsRegular() {
			continue
		}
		if !validPath("/"+fi.Name()) || strings.Contains(fi.Name(), "/") || fi.Name() == "" {
			return nil, "", errListing
		}
		out = append(out, sshEntry(path.Join(p, fi.Name()), fi))
	}
	return out, "", nil
}

func (r *sshReader) download(ctx context.Context, e entry, limit int64) ([]byte, error) {
	before, err := r.stat(ctx, e.name)
	if err != nil || before != e {
		return nil, errTransfer
	}
	file, err := r.fs.Open(path.Join(r.root, e.name))
	if err != nil {
		return nil, errTransfer
	}
	data, err := readFile(file, e.size, limit)
	if err != nil {
		return nil, err
	}
	after, err := r.stat(ctx, e.name)
	if err != nil || after != before {
		return nil, errTransfer
	}
	return data, nil
}
