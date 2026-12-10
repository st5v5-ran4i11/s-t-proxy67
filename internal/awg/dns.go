package awg

import "strings"

// --- DNS-пресеты (из amnezia-config-gen: routePresets.js → DNS_PRESETS) ---

// DnsPreset — DNS-пресет (имя + строка DNS-серверов для конфига).
type DnsPreset struct {
	ID    string
	Label string
	DNS   string
}

// DnsPresets — полный список из репо.
var DnsPresets = []DnsPreset{
	{
		ID:    "cloudflare",
		Label: "Cloudflare",
		DNS:   "1.1.1.1, 1.0.0.1, 2606:4700:4700::1111, 2606:4700:4700::1001",
	},
	{
		ID:    "google",
		Label: "Google",
		DNS:   "8.8.8.8, 2001:4860:4860::8888, 8.8.4.4, 2001:4860:4860::8844",
	},
	{
		ID:    "yandex",
		Label: "Yandex",
		DNS:   "77.88.8.8, 2a02:6b8::feed:0ff, 77.88.8.1, 2a02:6b8:0:1::feed:0ff",
	},
	{
		ID:    "yandex_safe",
		Label: "Yandex Safe",
		DNS:   "77.88.8.88, 2a02:6b8::feed:bad, 77.88.8.2, 2a02:6b8:0:1::feed:bad",
	},
	{
		ID:    "adguard",
		Label: "AdGuard",
		DNS:   "94.140.14.14, 2a10:50c0::ad1:ff, 94.140.15.15, 2a10:50c0::ad2:ff",
	},
	{
		ID:    "quad9",
		Label: "Quad9",
		DNS:   "9.9.9.9, 2620:fe::fe, 149.112.112.112, 2620:fe::9",
	},
	{
		ID:    "comss_one",
		Label: "Comss.one",
		DNS:   "83.220.169.155, 212.109.195.93",
	},
	{
		ID:    "malw_link",
		Label: "malw.link",
		DNS:   "80.253.249.40, 193.23.209.189, 2a12:bec4:1460:5b7::2, 2a01:ecc0:680:120::2",
	},
}

// DnsPresetsByIDs — возвращает пресеты по списку id (unknown пропускаются).
func DnsPresetsByIDs(ids []string) []DnsPreset {
	out := make([]DnsPreset, 0, len(ids))
	seen := make(map[string]bool)
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		for _, p := range DnsPresets {
			if p.ID == id {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// DNSAll — все пресеты разом.
func DNSAll() []DnsPreset {
	return DnsPresets
}

// RenderDNS — строка DNS-серверов по id пресета (для .conf / endpoint).
// Если id неизвестен — возвращает строку cloudflare (дефолт WARP-safe).
func RenderDNS(dnsID string) string {
	for _, p := range DnsPresets {
		if p.ID == dnsID {
			return p.DNS
		}
	}
	// fallback: cloudflare
	return "1.1.1.1, 1.0.0.1, 2606:4700:4700::1111, 2606:4700:4700::1001"
}
