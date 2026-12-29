//go:build linux

package service

import (
	"reflect"
	"testing"
)

func TestSystemctlArgs(t *testing.T) {
	cases := []struct {
		name   string
		user   bool
		action string
		svc    string
		want   []string
	}{
		{"系统级 start", false, "start", "nptunnels", []string{"start", "nptunnels"}},
		{"用户级 start", true, "start", "nptunnelc", []string{"--user", "start", "nptunnelc"}},
		{"系统级 daemon-reload", false, "daemon-reload", "", []string{"daemon-reload"}},
		{"用户级 daemon-reload", true, "daemon-reload", "", []string{"--user", "daemon-reload"}},
		{"系统级 is-active", false, "is-active", "nptunnels", []string{"is-active", "nptunnels"}},
		{"用户级 is-enabled", true, "is-enabled", "nptunnelc", []string{"--user", "is-enabled", "nptunnelc"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := systemctlArgs(c.user, c.action, c.svc)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("systemctlArgs(%v, %q, %q) = %v，期望 %v", c.user, c.action, c.svc, got, c.want)
			}
		})
	}
}
