package datasource

import (
	"testing"

	"github.com/somnifex/wekbgo/internal/testutil"
	secutils "github.com/somnifex/wekbgo/internal/utils"
)

func TestValidateConnectorBaseURLBlocksLoopback(t *testing.T) {
	secutils.ResetSSRFWhitelistForTest()
	t.Cleanup(secutils.ResetSSRFWhitelistForTest)

	err := ValidateConnectorBaseURL("http://127.0.0.1:8000")
	if err == nil {
		t.Fatal("expected loopback base_url to be rejected")
	}
}

func TestValidateConnectorBaseURLAllowsPublicHTTPS(t *testing.T) {
	testutil.PublicDNS(t)
	secutils.ResetSSRFWhitelistForTest()
	t.Cleanup(secutils.ResetSSRFWhitelistForTest)

	if err := ValidateConnectorBaseURL("https://open.feishu.cn"); err != nil {
		t.Fatalf("expected public base_url to pass: %v", err)
	}
}
