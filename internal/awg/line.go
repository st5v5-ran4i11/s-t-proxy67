package awg

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/model"
)

// LinePrefix — префикс AWG-строки, по которому парсер распознаёт AWG-ноду.
const LinePrefix = "awg://"

// RenderLine — компактная детерминированная строка параметров AWG-комбинации.
//
// Это КЛЮЧ ДЕДУПА и структурный кортеж AWG: (endpoint, port, mode, dns, cps, c5).
// I2-I5 и случайные CPS-пакеты — runtime-обфускация, в комбинацию не входят.
//
//	awg://engage.cloudflareclient.com:4500?mode=awg2&dns=cloudflare&cps=sip&c5=1
func RenderLine(endpoint string, port int, mode, dnsID, cpsProtocol string, c5 bool) string {
	c5Str := "0"
	if c5 {
		c5Str = "1"
	}
	q := url.Values{
		"mode": []string{mode},
		"dns":  []string{dnsID},
		"cps":  []string{cpsProtocol},
		"c5":   []string{c5Str},
	}
	return fmt.Sprintf("%s%s:%d?%s", LinePrefix, endpoint, port, q.Encode())
}

// ParseNodeFromLine — парсит awg:// строку, заполняет NodeInfo.
//
// Структурные поля комбинации (dns, cps, c5) хранятся в NodeInfo.Remark в
// формате "dns=<id>;cps=<proto>;c5=<0|1>", так как NodeInfo не имеет отдельных
// полей для AWG-комбинации. Валидность (endpoint, mode, dns, cps) проверяется;
// мусорные строки не попадают в пайплайн.
func ParseNodeFromLine(line string) (model.NodeInfo, bool) {
	node := model.NodeInfo{Raw: line}

	if !strings.HasPrefix(line, LinePrefix) {
		return node, false
	}

	u, err := url.Parse(line)
	if err != nil || u.Scheme != "awg" {
		return node, false
	}

	host := u.Hostname()
	portStr := u.Port()
	mode := u.Query().Get("mode")
	dnsID := u.Query().Get("dns")
	cps := u.Query().Get("cps")
	c5Str := u.Query().Get("c5")

	if host != DefaultWARPHostname {
		return node, false
	}

	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		return node, false
	}

	if !isKnownMode(mode) || !isKnownDns(dnsID) || !isKnownCps(cps) {
		return node, false
	}

	node.Protocol = "awg"
	node.Host = host
	node.Port = strconv.Itoa(port)
	node.Mode = mode
	node.Network = "udp"
	node.Remark = fmt.Sprintf("dns=%s;cps=%s;c5=%s", dnsID, cps, c5Str)

	return node, true
}

func isKnownMode(m string) bool {
	switch m {
	case ModeAWG2, ModeAWG3, ModeAWG31:
		return true
	}
	return false
}

func isKnownDns(id string) bool {
	for _, d := range DnsPresets {
		if d.ID == id {
			return true
		}
	}
	return false
}

func isKnownCps(c string) bool {
	for _, p := range CPSProtocols {
		if p == c {
			return true
		}
	}
	return false
}
