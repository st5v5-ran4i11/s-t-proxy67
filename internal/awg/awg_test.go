package awg

import (
	"fmt"
	"strings"
	"testing"
)

func TestGenerateAll(t *testing.T) {
	// Полный набор: modes(3) × dns(8) × cps(4) × cps5(2) × ports(6)
	cfgs := GenerateAll("engage.cloudflareclient.com",
		[]string{"cloudflare", "google", "yandex", "yandex_safe", "adguard", "quad9", "comss_one", "malw_link"},
		[]string{CPSStatic, CPSSIP, CPSSTUN, CPSDNS})

	expected := 3 * 8 * 4 * 2 * 6
	if len(cfgs) != expected {
		t.Errorf("GenerateAll: expected %d configs, got %d", expected, len(cfgs))
	}

	// Проверка уникальности (нет повторов).
	seen := make(map[string]bool)
	for _, c := range cfgs {
		key := fmt.Sprintf("%s|%s|%d|%s|%s|%t", c.Mode, c.Endpoint, c.UDPPort, c.DnsPresetID, c.CpsProtocol, c.Cps5)
		if seen[key] {
			t.Errorf("duplicate config: %v", key)
		}
		seen[key] = true
	}
}

func TestGenerateCPS(t *testing.T) {
	// Static
	res := GenerateCPS(CPSStatic, false)
	if res["I1"] == "" {
		t.Error("Static: I1 empty")
	}
	if !strings.HasPrefix(res["I1"], "<b 0x") {
		t.Errorf("Static: I1 not in WARP CPS format: %s", res["I1"])
	}

	// SIP (I1/I2 — hex-encoded SIP-пакеты, проверка на наличие hex-претфа)
	res = GenerateCPS(CPSSIP, true)
	if res["I1"] == "" || res["I2"] == "" {
		t.Error("SIP: I1/I2 empty")
	}
	if !strings.HasPrefix(res["I1"], "<b 0x") {
		t.Errorf("SIP: I1 not in WARP CPS format: %s", res["I1"][:40])
	}
	if !strings.HasPrefix(res["I2"], "<b 0x") {
		t.Errorf("SIP: I2 not in WARP CPS format: %s", res["I2"][:40])
	}

	// STUN
	res = GenerateCPS(CPSSTUN, false)
	if res["I1"] == "" {
		t.Error("STUN: I1 empty")
	}

	// DNS
	res = GenerateCPS(CPSDNS, false)
	if res["I1"] == "" {
		t.Error("DNS: I1 empty")
	}

	// QUIC
	res = GenerateCPS(CPSQUIC, false)
	if res["I1"] == "" {
		t.Error("QUIC: I1 empty")
	}
	if !strings.HasPrefix(res["I1"], "<b 0x") {
		t.Errorf("QUIC: I1 not in WARP CPS format: %s", res["I1"][:40])
	}

	// DTLS
	res = GenerateCPS(CPSDTLS, false)
	if res["I1"] == "" {
		t.Error("DTLS: I1 empty")
	}
}

func TestGenerateKeys(t *testing.T) {
	priv, pub := GenerateKeys()
	if priv == "" || pub == "" {
		t.Error("GenerateKeys: empty")
	}
}

func TestGenerateI2I5(t *testing.T) {
	i2, i3, i4, i5 := GenerateI2I5()
	if i2 == "" || i3 == "" || i4 == "" || i5 == "" {
		t.Error("GenerateI2I5: empty")
	}
	// Формат <b 0x...> <t> <r N>
	if !strings.HasPrefix(i2, "<b 0x") {
		t.Errorf("I2 not in format: %s", i2)
	}
}

func TestRenderConfig(t *testing.T) {
	c := Config{
		Mode:        ModeAWG2,
		Endpoint:    "engage.cloudflareclient.com",
		UDPPort:     4500,
		DnsPresetID: "cloudflare",
		CpsProtocol: CPSStatic,
	}

	priv, pub := GenerateKeys()
	dnsLine := "1.1.1.1, 1.0.0.1, 2606:4700:4700::1111, 2606:4700:4700::1001"

	conf := RenderConfig(c, priv, pub, dnsLine)

	// Проверка структуры
	if !strings.Contains(conf, "[Interface]") {
		t.Error("missing [Interface]")
	}
	if !strings.Contains(conf, "[Peer]") {
		t.Error("missing [Peer]")
	}
	if !strings.Contains(conf, "PrivateKey = ") {
		t.Error("missing PrivateKey")
	}
	if !strings.Contains(conf, "PublicKey = ") {
		t.Error("missing PublicKey")
	}
	if !strings.Contains(conf, "Endpoint = engage.cloudflareclient.com:4500") {
		t.Error("missing Endpoint")
	}
	if !strings.Contains(conf, "S1 = 0") {
		t.Error("AWG2 should have S1=0")
	}
}
