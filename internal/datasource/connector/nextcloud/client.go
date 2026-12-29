package nextcloud

import (
	"github.com/somnifex/wekbgo/internal/datasource/webdavclient"
	"net/url"
)

type entry = webdavclient.Entry

func newClient(cfg config) *webdavclient.Client {
	u, _ := url.Parse(cfg.baseURL)
	u.Path += "/remote.php/dav/files/" + cfg.username
	return webdavclient.New(u.String(), cfg.username, cfg.password, true)
}
