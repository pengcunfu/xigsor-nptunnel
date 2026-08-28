package cli

import (
	"testing"

	"nptunnel/internal/service"
)

func TestRunDispatch(t *testing.T) {
	cases := []struct {
		name string
		role service.Role
		args []string
		want int
	}{
		{"server version", service.RoleServer, []string{"version"}, 0},
		{"client version", service.RoleClient, []string{"--version"}, 0},
		{"server help", service.RoleServer, []string{"help"}, 0},
		{"client help", service.RoleClient, []string{"-h"}, 0},
		{"unknown cmd", service.RoleServer, []string{"bogus"}, 2},
		{"service no verb", service.RoleClient, []string{"service"}, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Run(c.role, c.args); got != c.want {
				t.Errorf("Run(%s, %v) = %d, 期望 %d", c.role, c.args, got, c.want)
			}
		})
	}
}

func TestBinNames(t *testing.T) {
	if got := binName(service.RoleServer); got != "nptunnel-server" {
		t.Errorf("binName(server) = %q", got)
	}
	if got := defaultConfigFile(service.RoleServer); got != "server.toml" {
		t.Errorf("defaultConfigFile(server) = %q", got)
	}
	if got := defaultConfigFile(service.RoleClient); got != "client.toml" {
		t.Errorf("defaultConfigFile(client) = %q", got)
	}
}
