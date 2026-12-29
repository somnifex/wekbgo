package remotefile

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/somnifex/wekbgo/internal/utils"
	"github.com/stretchr/testify/require"
)

// Require TLS before accepting credentials and on the independent passive socket.
func TestFTPS(t *testing.T) {
	utils.SetSSRFWhitelistFromRaw("127.0.0.1")
	t.Cleanup(utils.ResetSSRFWhitelistForTest)
	cert := httptest.NewTLSServer(nil)
	defer cert.Close()
	roots := x509.NewCertPool()
	roots.AddCert(cert.Certificate())
	for _, mode := range []string{"ftps_explicit", "ftps_implicit"} {
		t.Run(mode, func(t *testing.T) {
			l, err := net.Listen("tcp4", "127.0.0.1:0")
			require.NoError(t, err)
			defer l.Close()
			result := make(chan error, 1)
			go func() { result <- serveFTPS(l, cert.TLS, mode == "ftps_explicit") }()
			c := config{host: "127.0.0.1", port: strconv.Itoa(l.Addr().(*net.TCPAddr).Port), mode: mode, user: "reader", password: "test", root: "/"}
			r, err := connectFTP(t.Context(), c, &tls.Config{ServerName: c.host, RootCAs: roots, MinVersion: tls.VersionTLS12})
			require.NoError(t, err)
			defer r.close()
			data, err := r.download(t.Context(), entry{name: "/read.txt", size: 4}, 10)
			require.NoError(t, err)
			require.Equal(t, "data", string(data))
			require.NoError(t, <-result)
		})
	}
}

func serveFTPS(l net.Listener, cfg *tls.Config, explicit bool) error {
	control, err := l.Accept()
	if err != nil {
		return err
	}
	defer control.Close()
	deadline := time.Now().Add(8 * time.Second)
	control.SetDeadline(deadline)
	if explicit {
		fmt.Fprint(control, "220 ready\r\n")
		s, err := bufio.NewReader(control).ReadString('\n')
		if err != nil || s != "AUTH TLS\r\n" {
			return fmt.Errorf("expected AUTH TLS")
		}
		fmt.Fprint(control, "234 upgrade\r\n")
	}
	control = tls.Server(control, cfg)
	if !explicit {
		fmt.Fprint(control, "220 ready\r\n")
	}
	passive, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer passive.Close()
	passive.(*net.TCPListener).SetDeadline(deadline)
	input := bufio.NewReader(control)
	protected := false
	for {
		cmd, err := input.ReadString('\n')
		if err != nil {
			return err
		}
		switch strings.TrimSpace(cmd) {
		case "USER reader":
			fmt.Fprint(control, "331 password\r\n")
		case "PASS test":
			fmt.Fprint(control, "230 logged in\r\n")
		case "FEAT":
			fmt.Fprint(control, "211 End\r\n")
		case "TYPE I", "PBSZ 0", "OPTS UTF8 ON":
			fmt.Fprint(control, "200 ok\r\n")
		case "PROT P":
			protected = true
			fmt.Fprint(control, "200 protected\r\n")
		case "EPSV":
			fmt.Fprintf(control, "229 Entering Extended Passive Mode (|||%d|)\r\n", passive.Addr().(*net.TCPAddr).Port)
		case "RETR /read.txt":
			if !protected {
				return fmt.Errorf("missing PROT P")
			}
			fmt.Fprint(control, "150 opening\r\n")
			raw, err := passive.Accept()
			if err != nil {
				return err
			}
			defer raw.Close()
			raw.SetDeadline(deadline)
			data := tls.Server(raw, cfg)
			if _, err := io.WriteString(data, "data"); err != nil {
				return err
			}
			data.Close()
			_, err = fmt.Fprint(control, "226 done\r\n")
			return err
		default:
			return fmt.Errorf("unexpected FTP command")
		}
	}
}
