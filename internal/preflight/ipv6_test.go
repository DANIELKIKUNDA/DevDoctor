package preflight

import (
	"context"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"net"
	"testing"
)

func TestIPv6ServiceAddress(t *testing.T) {
	l, err := net.Listen("tcp6", "[::1]:0")
	port := 1
	if err == nil {
		defer l.Close()
		port = l.Addr().(*net.TCPAddr).Port
	}
	cfg := config.PreflightConfig{Services: map[string]config.ServiceRequirement{"v6": {Host: "::1", Port: port, Timeout: "500ms"}}}
	s := Run(context.Background(), t.TempDir(), t.TempDir(), cfg)
	for _, c := range s.Checks {
		if c.ID == "service.v6" {
			host, _, e := net.SplitHostPort(c.Expected)
			if e != nil || host != "::1" || err == nil && c.Status != StatusPass {
				t.Fatal(c, e)
			}
			return
		}
	}
	t.Fatal("missing service.v6")
}
