package awg

import (
	"fmt"
	"strings"
)

// Config — одна комбинация параметров AWG-конфига (один из сгенерированных "вариантов").
type Config struct {
	// Mode — AWG-режим: ModeAWG2, ModeAWG3, ModeAWG31.
	Mode string

	// Endpoint — hostname или IP Cloudflare WARP.
	Endpoint string

	// UDPPort — один из WARPUDPPorts (для WARP-шаблонов 4500 по умолчанию).
	UDPPort int

	// DnsPresetID — id из DnsPresets (routePresets.js).
	DnsPresetID string

	// CpsProtocol — CPS: "static" / "sip" / "stun" / "dns".
	CpsProtocol string

	// Cps5 — добавлять I2..I5 pre-handshake (аналог cps5=1 в репо).
	Cps5 bool
}

// GenerateAll — полный набор "всех возможных сочетаний":
//
//	 modes (3) × DnsPresets (8) × CpsProtocols (4) × Cps5 (2) × WARPUDPPorts (6)
//
// Endpoint берётся из параметра (hostname или IP). Результат — плоский список
// уникальных комбинаций (порядок детерминированный, без повторов).
func GenerateAll(endpoint string, dnsIDs []string, cpsProtocols []string) []Config {
	return GenerateAllWith(endpoint, nil, dnsIDs, cpsProtocols, nil, nil)
}

// GenerateAllWith — набор комбинаций AWG по заданным параметрам.
//
// Если список nil — используется полный набор (all modes, all dns, all cps, both cps5, all ports).
func GenerateAllWith(endpoint string, modes, dnsIDs, cpsProtocols []string, cps5s []bool, ports []int) []Config {
	if endpoint == "" {
		endpoint = DefaultWARPHostname
	}
	if modes == nil {
		modes = []string{ModeAWG2, ModeAWG3, ModeAWG31}
	}

	// Разрешённые dns / cps (unknown пропускаются).
	dnsList := DnsPresetsByIDs(dnsIDs)
	cpsList := filterCps(cpsProtocols)

	if cps5s == nil {
		cps5s = []bool{false, true}
	}
	if ports == nil {
		ports = WARPUDPPorts
	}

	out := make([]Config, 0)
	for _, mode := range modes {
		for _, dns := range dnsList {
			for _, cps := range cpsList {
				for _, withExtra := range cps5s {
					for _, port := range ports {
						out = append(out, Config{
							Mode:        mode,
							Endpoint:    endpoint,
							UDPPort:     port,
							DnsPresetID: dns.ID,
							CpsProtocol: cps,
							Cps5:        withExtra,
						})
					}
				}
			}
		}
	}
	return out
}

// filterCps — оставляет только известные CPS-протоколы (unknown пропускаются).
func filterCps(list []string) []string {
	out := make([]string, 0, len(list))
	known := make(map[string]bool)
	for _, p := range CPSProtocols {
		known[p] = true
	}
	for _, p := range list {
		if known[p] {
			out = append(out, p)
		}
	}
	return out
}


// --- Конфиг-текст ---

// RenderConfig — рендерит AWG .conf из комбинации Config + пары ключей.
func RenderConfig(c Config, privKey, pubKey string, dnsLine string) string {
	var sb strings.Builder

	// [Interface]
	sb.WriteString("[Interface]\n")
	sb.WriteString("PrivateKey = ")
	sb.WriteString(privKey)
	sb.WriteString("\n")
	sb.WriteString("Address = 100.65.x.x/32\n")

	if c.DnsPresetID != "" {
		sb.WriteString("DNS = ")
		sb.WriteString(dnsLine)
		sb.WriteString("\n")
	}

	// WARP-safe: S1..S4=0, H1..H4=1..4, MTU=1280 (AWG 2.0) или timings (AWG 3.x).
	if c.Mode == ModeAWG2 {
		sb.WriteString("MTU = 1280\n")
		sb.WriteString("Jc = 3\n")
		sb.WriteString("Jmin = 64\n")
		sb.WriteString("Jmax = 128\n")
	} else {
		// AWG 3.x timings defaults.
		sb.WriteString(fmt.Sprintf("RekeyAfterTime = %s\n", AWG3DefaultTimings.RekeyAfterTime))
		sb.WriteString(fmt.Sprintf("RekeyTimeout = %s\n", AWG3DefaultTimings.RekeyTimeout))
		sb.WriteString(fmt.Sprintf("RejectAfterTime = %s\n", AWG3DefaultTimings.RejectAfterTime))
		sb.WriteString(fmt.Sprintf("KeepaliveTimeout = %s\n", AWG3DefaultTimings.KeepaliveTimeout))
		sb.WriteString(fmt.Sprintf("MaxHandshakeAttempts = %s\n", AWG3DefaultTimings.MaxHandshakeAttempts))
		if c.Mode == ModeAWG31 {
			sb.WriteString("VpnProtocolVersion = 3.1\n")
		}
	}

	// S1..S4 = 0 (WARP-safe)
	sb.WriteString("S1 = 0\n")
	sb.WriteString("S2 = 0\n")
	sb.WriteString("S3 = 0\n")
	sb.WriteString("S4 = 0\n")
	// H1..H4 = 1,2,3,4 (WARP-safe)
	sb.WriteString("H1 = 1\n")
	sb.WriteString("H2 = 2\n")
	sb.WriteString("H3 = 3\n")
	sb.WriteString("H4 = 4\n")

	// CPS I1..I5
	cps := GenerateCPS(c.CpsProtocol, c.Cps5)
	for _, k := range []string{"I1", "I2", "I3", "I4", "I5"} {
		if v, ok := cps[k]; ok && v != "" {
			sb.WriteString(k)
			sb.WriteString(" = ")
			sb.WriteString(v)
			sb.WriteString("\n")
		}
	}

	// [Peer]
	sb.WriteString("\n[Peer]\n")
	sb.WriteString("PublicKey = ")
	sb.WriteString(pubKey)
	sb.WriteString("\n")
	sb.WriteString("Endpoint = ")
	sb.WriteString(c.Endpoint)
	sb.WriteString(":")
	sb.WriteString(fmt.Sprintf("%d", c.UDPPort))
	sb.WriteString("\n")
	sb.WriteString("AllowedIPs = 0.0.0.0/0, ::/0\n")
	if c.Mode == ModeAWG2 {
		sb.WriteString("PersistentKeepalive = 25\n")
	} else {
		sb.WriteString(fmt.Sprintf("PersistentKeepalive = %s\n", AWG3DefaultTimings.PersistentKeepalive))
	}

	return sb.String()
}
