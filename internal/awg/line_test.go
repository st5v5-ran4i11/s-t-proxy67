package awg

import (
	"strconv"
	"strings"
	"testing"
)

func TestLineRoundTrip(t *testing.T) {
	cases := []struct {
		endpoint string
		port     int
		mode     string
		dns      string
		cps      string
		c5       bool
	}{
		{DefaultWARPHostname, 4500, ModeAWG2, "cloudflare", CPSStatic, true},
		{DefaultWARPHostname, 1701, ModeAWG3, "yandex_safe", CPSSIP, false},
		{DefaultWARPHostname, 2408, ModeAWG31, "adguard", CPSSTUN, true},
		{DefaultWARPHostname, 500, ModeAWG2, "quad9", CPSDNS, false},
	}
	for _, c := range cases {
		line := RenderLine(c.endpoint, c.port, c.mode, c.dns, c.cps, c.c5)
		node, ok := ParseNodeFromLine(line)
		if !ok {
			t.Fatalf("ParseNodeFromLine(%q) = false, want true", line)
		}
		if node.Protocol != "awg" {
			t.Errorf("Protocol = %q, want awg", node.Protocol)
		}
		if node.Host != c.endpoint {
			t.Errorf("Host = %q, want %q", node.Host, c.endpoint)
		}
		if node.Port != strconv.Itoa(c.port) {
			t.Errorf("Port = %q, want %d", node.Port, c.port)
		}
		if node.Mode != c.mode {
			t.Errorf("Mode = %q, want %q", node.Mode, c.mode)
		}
		if node.Network != "udp" {
			t.Errorf("Network = %q, want udp", node.Network)
		}
		c5flag := "0"
		if c.c5 {
			c5flag = "1"
		}
		if !strings.Contains(node.Remark, "dns="+c.dns) ||
			!strings.Contains(node.Remark, "cps="+c.cps) ||
			!strings.Contains(node.Remark, "c5="+c5flag) {
			t.Errorf("Remark = %q, want dns=%s cps=%s c5=%s", node.Remark, c.dns, c.cps, c5flag)
		}
	}
}

func TestParseNodeFromLineRejects(t *testing.T) {
	bad := []string{
		"vless://1.2.3.4:443?security=reality",  // other protocol
		"awg://1.2.3.4:4500?mode=awg2&dns=cf&cps=static&c5=1", // wrong host
		"awg://" + DefaultWARPHostname + ":0?mode=awg2&dns=cloudflare&cps=static&c5=1",
		"awg://" + DefaultWARPHostname + ":4500?mode=awgX&dns=cloudflare&cps=static&c5=1",
		"awg://" + DefaultWARPHostname + ":4500?mode=awg2&dns=nosuchdns&cps=static&c5=1",
		"awg://" + DefaultWARPHostname + ":4500?mode=awg2&dns=cloudflare&cps=nosuch&c5=1",
		"",
	}
	for _, line := range bad {
		if _, ok := ParseNodeFromLine(line); ok {
			t.Errorf("ParseNodeFromLine(%q) = true, want false", line)
		}
	}
}
