package deep

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/awg"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/checker/parser"
	"github.com/st5v5-ran4i11/Skibidi_toilet_VPN/internal/model" // ПОДКЛЮЧЕНО
)

// WARP peer public key — фиксированный Cloudflare WARP (engage.cloudflareclient.com).
// WARP-серверы Cloudflare используют этот публичный X25519-ключ для WireGuard-туннеля.
const warpPeerPublicKey = "xlTvw9l0d9JrgoGuqTNIcl4MCnEa/MSeC52DrCHxw3A="

// ============================================================================
// ГЕНЕРАЦИЯ ПОЛНОЙ КОНФИГУРАЦИИ SING-BOX
// ============================================================================

// MarshalSingBoxConfig собирает полноценный конфиг sing-box:
//
//   - mixed inbound на localhost
//   - proxy outbound из NodeInfo
//   - direct outbound
//   - весь трафик через proxy
//
// ИСПРАВЛЕНО: Тип аргумента изменен на model.NodeInfo
// marshalAWGEndpoint собирает конфиг sing-box для WARP-AWG проверки (wireguard endpoint).
//
// В отличие от proxy outbound, AWG — это wireguard ENDPOINT (туннель), который
// подключается к WARP-серверу Cloudflare. Механизм: mixed inbound → route к
// wireguard endpoint. Конфиг валиден на LX-бинарнике (см. /tmp/awg_mixed.json).
//
// Структурные поля комбинации (dns, cps, c5, mode) берутся из NodeInfo:
//   - Mode      — node.Mode (awg2/awg3/awg31)
//   - Remark    — "dns=<id>;cps=<proto>;c5=<0|1>" (заполняется parseAWG)
//   - Host      — WARP endpoint hostname
//   - Port      — WARP UDP-порт
func marshalAWGEndpoint(node model.NodeInfo, port, warpPort int) ([]byte, error) {
	// Парсим Remark: dns=<id>;cps=<proto>;c5=<0|1>
	dnsID, cpsProto, c5Str := "", "", ""
	for _, part := range strings.Split(node.Remark, ";") {
		k, v, found := strings.Cut(part, "=")
		if !found {
			continue
		}
		switch k {
		case "dns":
			dnsID = v
		case "cps":
			cpsProto = v
		case "c5":
			c5Str = v
		}
	}

	cfg := awg.Config{
		Mode:        node.Mode,
		Endpoint:    node.Host,
		UDPPort:     warpPort,
		DnsPresetID: dnsID,
		CpsProtocol: cpsProto,
		Cps5:        c5Str == "1",
	}

	// Валидация и генерация ключей.
	if cfg.Mode == "" {
		cfg.Mode = awg.ModeAWG2
	}
	if cfg.DnsPresetID == "" {
		cfg.DnsPresetID = "cloudflare"
	}
	if cfg.CpsProtocol == "" {
		cfg.CpsProtocol = awg.CPSStatic
	}

	// Генерируем X25519-пару для клиента; WARP-пир использует фиксированный Cloudflare key.
	privKey, _ := awg.GenerateKeys()
	dnsLine := awg.RenderDNS(cfg.DnsPresetID)
	conf := awg.RenderConfig(cfg, privKey, warpPeerPublicKey, dnsLine)

	// Парсим .conf в endpoint-мапу (wireguard endpoint schema).
	ep, err := parseAWGConfToEndpoint(conf, cfg)
	if err != nil {
		return nil, fmt.Errorf("parse awg config: %w", err)
	}

	directOutbound := map[string]any{
		"type": "direct",
		"tag":  "direct",
	}

	mixedInbound := map[string]any{
		"type":        "mixed",
		"tag":         "mixed-in",
		"listen":      "127.0.0.1",
		"listen_port": port,
	}

	config := map[string]any{
		"log": map[string]any{
			"level":     "error",
			"timestamp": false,
		},

		"endpoints": []any{
			ep,
		},

		"inbounds": []any{
			mixedInbound,
		},

		"outbounds": []any{
			directOutbound,
		},

		"route": map[string]any{
			"rules": []any{
				map[string]any{
					"inbound":  []string{"mixed-in"},
					"outbound": "awg-ep",
				},
			},
			"final": "direct",
		},
	}

	jsonData, err := json.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("marshal awg sing-box config: %w", err)
	}

	return jsonData, nil
}

// parseAWGConfToEndpoint — разбирает .conf-строку (RenderConfig) в map для
// wireguard endpoint (top-level endpoints[] в LX-схеме).
func parseAWGConfToEndpoint(conf string, cfg awg.Config) (map[string]any, error) {
	ep := map[string]any{
		"type":  "wireguard",
		"tag":   "awg-ep",
		"system": false,
	}

	// Читаем секции .conf-файла.
	var privKey string
	mtu := 1420
	if cfg.Mode == awg.ModeAWG2 {
		mtu = 1280
	}
	var keepalive int = 25
	var jc, jmin, jmax int
	var s1, s2, s3, s4 int
	var h1, h2, h3, h4 int
	i1, i2, i3, i4, i5 := "", "", "", "", ""
	var rekeyAfter, rekeyTimeout, rejectAfter, keepaliveTimeout, maxHandshake string
	var c5 bool
	var masqSip, masqDns, masqQuic, masqDnsQuic bool

	for _, line := range strings.Split(conf, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "[Interface]" || line == "[Peer]":
		case strings.HasPrefix(line, "PrivateKey = "):
			privKey = strings.TrimPrefix(line, "PrivateKey = ")
		case strings.HasPrefix(line, "MTU = "):
			fmt.Sscan(strings.TrimPrefix(line, "MTU = "), &mtu)
		case strings.HasPrefix(line, "PersistentKeepalive = "):
			fmt.Sscan(strings.TrimPrefix(line, "PersistentKeepalive = "), &keepalive)
		case strings.HasPrefix(line, "Jc = "):
			fmt.Sscan(strings.TrimPrefix(line, "Jc = "), &jc)
		case strings.HasPrefix(line, "Jmin = "):
			fmt.Sscan(strings.TrimPrefix(line, "Jmin = "), &jmin)
		case strings.HasPrefix(line, "Jmax = "):
			fmt.Sscan(strings.TrimPrefix(line, "Jmax = "), &jmax)
		case strings.HasPrefix(line, "S1 = "):
			fmt.Sscan(strings.TrimPrefix(line, "S1 = "), &s1)
		case strings.HasPrefix(line, "S2 = "):
			fmt.Sscan(strings.TrimPrefix(line, "S2 = "), &s2)
		case strings.HasPrefix(line, "S3 = "):
			fmt.Sscan(strings.TrimPrefix(line, "S3 = "), &s3)
		case strings.HasPrefix(line, "S4 = "):
			fmt.Sscan(strings.TrimPrefix(line, "S4 = "), &s4)
		case strings.HasPrefix(line, "H1 = "):
			fmt.Sscan(strings.TrimPrefix(line, "H1 = "), &h1)
		case strings.HasPrefix(line, "H2 = "):
			fmt.Sscan(strings.TrimPrefix(line, "H2 = "), &h2)
		case strings.HasPrefix(line, "H3 = "):
			fmt.Sscan(strings.TrimPrefix(line, "H3 = "), &h3)
		case strings.HasPrefix(line, "H4 = "):
			fmt.Sscan(strings.TrimPrefix(line, "H4 = "), &h4)
		case strings.HasPrefix(line, "I1 = "):
			i1 = strings.TrimPrefix(line, "I1 = ")
		case strings.HasPrefix(line, "I2 = "):
			i2 = strings.TrimPrefix(line, "I2 = ")
		case strings.HasPrefix(line, "I3 = "):
			i3 = strings.TrimPrefix(line, "I3 = ")
		case strings.HasPrefix(line, "I4 = "):
			i4 = strings.TrimPrefix(line, "I4 = ")
		case strings.HasPrefix(line, "I5 = "):
			i5 = strings.TrimPrefix(line, "I5 = ")
		case strings.HasPrefix(line, "RekeyAfterTime = "):
			rekeyAfter = strings.TrimPrefix(line, "RekeyAfterTime = ")
		case strings.HasPrefix(line, "RekeyTimeout = "):
			rekeyTimeout = strings.TrimPrefix(line, "RekeyTimeout = ")
		case strings.HasPrefix(line, "RejectAfterTime = "):
			rejectAfter = strings.TrimPrefix(line, "RejectAfterTime = ")
		case strings.HasPrefix(line, "KeepaliveTimeout = "):
			keepaliveTimeout = strings.TrimPrefix(line, "KeepaliveTimeout = ")
		case strings.HasPrefix(line, "MaxHandshakeAttempts = "):
			maxHandshake = strings.TrimPrefix(line, "MaxHandshakeAttempts = ")
		case strings.HasPrefix(line, "C5 = "):
			c5 = strings.TrimPrefix(line, "C5 = ") == "1"
		case strings.HasPrefix(line, "SIP = "):
			masqSip = strings.TrimPrefix(line, "SIP = ") == "1"
		case strings.HasPrefix(line, "DNS = ") && !strings.HasPrefix(line, "DNS = "):
			// (не возможно, но для полноты)
		}
	}

	ep["mtu"] = mtu
	ep["address"] = []string{"100.65.0.1/32"}
	ep["private_key"] = privKey

	peers := map[string]any{
		"address":    cfg.Endpoint,
		"port":       cfg.UDPPort,
		"public_key": warpPeerPublicKey,
		"allowed_ips": []string{"0.0.0.0/0", "::/0"},
	}
	if keepalive > 0 {
		peers["persistent_keepalive_interval"] = keepalive
	}
	ep["peers"] = []any{peers}

	// AWG2: jc/jmin/jmax + S/H
	ep["jc"] = jc
	ep["jmin"] = jmin
	ep["jmax"] = jmax
	ep["s1"] = s1
	ep["s2"] = s2
	ep["s3"] = s3
	ep["s4"] = s4
	ep["h1"] = h1
	ep["h2"] = h2
	ep["h3"] = h3
	ep["h4"] = h4

	// I1..I5 (только непустые)
	if i1 != "" {
		ep["i1"] = i1
	}
	if i2 != "" {
		ep["i2"] = i2
	}
	if i3 != "" {
		ep["i3"] = i3
	}
	if i4 != "" {
		ep["i4"] = i4
	}
	if i5 != "" {
		ep["i5"] = i5
	}

	// AWG3.1 timings
	if rekeyAfter != "" {
		ep["rekey_after_time"] = rekeyAfter
	}
	if rekeyTimeout != "" {
		ep["rekey_timeout"] = rekeyTimeout
	}
	if rejectAfter != "" {
		ep["reject_after_time"] = rejectAfter
	}
	if keepaliveTimeout != "" {
		ep["keepalive_timeout"] = keepaliveTimeout
	}
	if maxHandshake != "" {
		ep["max_handshake_attempts"] = maxHandshake
	}

	// masquerade (AWG3.1)
	if c5 {
		masq := map[string]any{}
		if masqSip {
			masq["sip"] = true
		}
		if masqDns {
			masq["dns"] = true
		}
		if masqQuic {
			masq["quic"] = true
		}
		if masqDnsQuic {
			masq["dns_quic"] = true
		}
		if len(masq) > 0 {
			ep["masquerade"] = masq
		}
	}

	return ep, nil
}

func MarshalSingBoxConfig(node model.NodeInfo, port int) ([]byte, error) {
	if node.Protocol == "" {
		return nil, fmt.Errorf("empty node protocol")
	}

	if node.Host == "" {
		return nil, fmt.Errorf("empty node host")
	}

	if node.Port == "" {
		return nil, fmt.Errorf("empty node port")
	}

	serverPort, err := strconv.Atoi(node.Port)
	if err != nil || serverPort <= 0 || serverPort > 65535 {
		return nil, fmt.Errorf("invalid node port: %q", node.Port)
	}

	// AWG/WARP: wireguard endpoint + mixed inbound + route (не proxy outbound).
	if node.Protocol == "awg" {
		return marshalAWGEndpoint(node, port, serverPort)
	}

	if port <= 0 || port > 65535 {
		return nil, fmt.Errorf("invalid local proxy port: %d", port)
	}

	// Используем твою существующую полноценную систему builders:
	// ИСПРАВЛЕНО: Функция BuildSingBoxOutbound в файле node_parser.go
	// также должна принимать тип model.NodeInfo
	proxyOutbound, err := parser.BuildSingBoxOutbound(node, "proxy")
	if err != nil {
		return nil, fmt.Errorf("build sing-box outbound: %w", err)
	}

	directOutbound := map[string]any{
		"type": "direct",
		"tag":  "direct",
	}

	mixedInbound := map[string]any{
		"type":        "mixed",
		"tag":         "mixed-in",
		"listen":      "127.0.0.1",
		"listen_port": port,
	}

	config := map[string]any{
		"log": map[string]any{
			"level":     "error",
			"timestamp": false,
		},

		"inbounds": []any{
			mixedInbound,
		},

		"outbounds": []any{
			proxyOutbound,
			directOutbound,
		},

		"route": map[string]any{
			"final":                 "proxy",
			"auto_detect_interface": true,
		},
	}

	jsonData, err := json.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("marshal sing-box config: %w", err)
	}

	return jsonData, nil
}

// ============================================================================
// СЕТЕВЫЕ УТИЛИТЫ
// ============================================================================

// freePort находит свободный TCP-порт для локального mixed inbound.
func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("listen free port: %w", err)
	}
	defer listener.Close()

	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("failed to get TCP address")
	}

	return addr.Port, nil
}

// Резерв портов: два параллельных AdvancedCheck не могут получить один и тот же
// эфемерный порт. freePort закрывает probe-listener, и ядро может выдать тот же порт
// следующему воркеру, пока sing-box первого ещё не успел его занять (TOCTOU).
// Порт резервируется на всё время проверки и освобождается через releasePort.
var (
	reservedPortsMu sync.Mutex
	reservedPorts   = make(map[int]struct{})
)

// reservePort находит свободный порт и блокирует его от других воркеров.
func reservePort() (int, error) {
	for {
		port, err := freePort()
		if err != nil {
			return 0, err
		}

		reservedPortsMu.Lock()
		if _, busy := reservedPorts[port]; !busy {
			reservedPorts[port] = struct{}{}
			reservedPortsMu.Unlock()
			return port, nil
		}
		reservedPortsMu.Unlock()
	}
}

// releasePort возвращает порт в пул свободных (вызывать defer'ом в AdvancedCheck).
func releasePort(port int) {
	reservedPortsMu.Lock()
	delete(reservedPorts, port)
	reservedPortsMu.Unlock()
}

// waitProxy ждёт появления TCP listener локального mixed inbound.
func waitProxy(
	ctx context.Context,
	port int,
	timeout time.Duration,
) bool {
	if timeout <= 0 {
		timeout = 4 * time.Second
	}

	deadline := time.NewTimer(timeout)
	defer deadline.Stop()

	address := fmt.Sprintf("127.0.0.1:%d", port)

	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return false

		case <-deadline.C:
			return false

		default:
			conn, err := net.DialTimeout(
				"tcp",
				address,
				200*time.Millisecond,
			)

			if err == nil {
				_ = conn.Close()
				return true
			}

			select {
			case <-ctx.Done():
				return false

			case <-deadline.C:
				return false

			case <-ticker.C:
			}
		}
	}
}

// newProxyClient создаёт HTTP-клиент, работающий через локальный mixed inbound.
func newProxyClient(
	proxyURL string,
	timeout time.Duration,
) *http.Client {
	proxy, err := url.Parse(proxyURL)
	if err != nil {
		return &http.Client{
			Timeout: timeout,
		}
	}

	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyURL(proxy),
		ForceAttemptHTTP2:     false,
		DisableKeepAlives:     true,
		MaxIdleConns:          0,
		MaxIdleConnsPerHost:   0,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,

		DialContext: (&net.Dialer{
			Timeout:   timeout,
			KeepAlive: -1,
		}).DialContext,
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout,

		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {
			if len(via) >= 3 {
				return http.ErrUseLastResponse
			}

			return nil
		},
	}
}

// checkService выполняет проверку сервиса через локальный proxy.
func checkService(
	ctx context.Context,
	client *http.Client,
	target string,
) (bool, time.Duration) {
	start := time.Now()

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		target,
		nil,
	)
	if err != nil {
		return false, 0
	}

	req.Header.Set(
		"User-Agent",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
	)

	req.Header.Set(
		"Range",
		"bytes=0-0",
	)

	resp, err := client.Do(req)
	if err != nil {
		return false, time.Since(start)
	}
	defer resp.Body.Close()

	_, _ = io.CopyN(io.Discard, resp.Body, 1024)

	latency := time.Since(start)

	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return true, latency
	}

	return false, latency
}
