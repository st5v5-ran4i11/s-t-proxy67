package awg

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"math/big"
)

// --- CPS-протоколы (из amnezia-config-gen: cps/protocols.js) ---
//
//	Static — проверенный бинарный WARP CPS payload (magic byte + заголовок).
//	SIP    — рандомизированная SIP INVITE / 100 Trying пара.
//	STUN   — STUN Binding Request с CRC32 FINGERPRINT.
//	DNS    — DNS response-шаблон (<r 2><b 0x…>).
//
// Экспериментальные quic/dtls в генератор не включены (interop не подтверждён).

// Идентификаторы CPS-протоколов.
const (
	CPSStatic = "static"
	CPSSIP   = "sip"
	CPSSTUN   = "stun"
	CPSDNS    = "dns"
)

// CPSProtocols — варианты CPS для генерации (как AUTO_PROTOCOLS в репо + dns).
var CPSProtocols = []string{CPSStatic, CPSSIP, CPSSTUN, CPSDNS}

// --- Static: WARP-CPS binary payloads (warpCpsPayloads.js) ---

// WARP_CPS_BINARY_PAYLOADS — 3 проверенных payload'а (magic 0xce/0xc7/0xc1).
// Полный hex в payloads.go.
// GenerateStaticCPS — случайный payload из WARP-пула (ready I1 value).
func GenerateStaticCPS() string {
	if len(WARP_CPS_BINARY_PAYLOADS) == 0 {
		return ""
	}
	return WARP_CPS_BINARY_PAYLOADS[int(randRange(len(WARP_CPS_BINARY_PAYLOADS)))]
}

// --- SIP: генерация пары I1/I2 (generateSipCpsPair, warpCpsPayloads.js) ---
//
// Fake SIP dialog перед WireGuard handshake: INVITE + 100 Trying,
// Call-ID и branch рандомизированы на каждый call — нет статичной DPI-сигнатуры.
func GenerateSipCpsPair() (I1, I2 string) {
	branch := fmt.Sprintf("z9hG4bK%d", randN(100000000, 999999999))
	callId := fmt.Sprintf("%d@pc33.atlanta.com", randN(100000000, 999999999))
	tag := fmt.Sprintf("%d", randN(1000000000, 9999999999))
	cseq := randN(10000, 99999)

	invite := []string{
		"INVITE sip:bob@biloxi.com SIP/2.0",
		"Via: SIP/2.0/UDP pc33.atlanta.com;branch=" + branch,
		"Max-Forwards: 70",
		"To: Bob <sip:bob@biloxi.com>",
		"From: Alice <sip:alice@atlanta.com>;tag=" + tag,
		"Call-ID: " + callId,
		"CSeq: " + fmt.Sprintf("%d INVITE", cseq),
		"Contact: <sip:alice@pc33.atlanta.com>",
		"Content-Type: application/sdp",
		"Content-Length: 0",
		"",
		"",
	}

	trying := []string{
		"SIP/2.0 100 Trying",
		"Via: SIP/2.0/UDP pc33.atlanta.com;branch=" + branch,
		"To: Bob <sip:bob@biloxi.com>",
		"From: Alice <sip:alice@atlanta.com>;tag=" + tag,
		"Call-ID: " + callId,
		"CSeq: " + fmt.Sprintf("%d INVITE", cseq),
		"Content-Length: 0",
		"",
		"",
	}

	I1 = "<b 0x" + toHex(joinCRLF(invite)) + ">"
	I2 = "<b 0x" + toHex(joinCRLF(trying)) + ">"
	return
}

// --- STUN: Binding Request с CRC32 FINGERPRINT (cpsGenerator.js) ---
func GenerateStunCPS() string {
	const (
		magic   = 0x2112A442
		msgType = 0x0001 // Binding Request
	)

	var buf [36]byte
	binary.BigEndian.PutUint32(buf[0:4], magic)
	binary.BigEndian.PutUint16(buf[4:6], msgType)
	// msgLen заполняется ниже
	binary.BigEndian.PutUint32(buf[8:12], 0x00F100F1<<0) // cookie hi
	binary.BigEndian.PutUint16(buf[12:14], 0x00F1)        // cookie lo

	var tx [12]byte
	if _, err := rand.Read(tx[:]); err != nil {
		for i := range tx {
			tx[i] = byte(i * 13)
		}
	}
	copy(buf[16:28], tx[:])

	// FINGERPRINT: type 0x8028, len 4, CRC32(msg[0:32]) xor 0xDEADBEEF
	binary.BigEndian.PutUint16(buf[28:30], 0x8028)
	binary.BigEndian.PutUint16(buf[30:32], 4)
	sum := crc32IEEE(buf[:32]) ^ 0xDEADBEEF
	binary.BigEndian.PutUint32(buf[32:36], sum)
	binary.BigEndian.PutUint16(buf[6:8], 36)

	return "<b 0x" + toHexBytes(buf[:36]) + ">"
}

// --- DNS: response-шаблон (cps/dns.js) ---
var dnsNames = []string{"cloudflare.com", "google.com", "icloud.com"}

func GenerateDNSTemplate() string {
	name := dnsNames[randN(0, len(dnsNames)-1)]

	var q []byte
	for _, part := range splitDots(name) {
		q = append(q, byte(len(part)))
		q = append(q, part...)
	}
	q = append(q, 0, 1, 0, 1, 0) // root + A + IN

	body := []byte{0x81, 0x80, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00}
	body = append(body, q...)
	// answer: pointer 0xc00c, A, IN, ttl 300 (0x012c), rdlen 4, 1.1.1.1
	body = append(body, 0xc0, 0x0c, 0x00, 0x01, 0x00, 0x01, 0x01, 0x2c, 0x00, 0x04, 1, 1, 1, 1)

	return "<r 2><b 0x" + toHexBytes(body) + ">"
}

func splitDots(name string) []string {
	var out []string
	cur := ""
	for _, c := range name {
		if c == '.' {
			out = append(out, cur)
			cur = ""
		} else {
			cur += string(c)
		}
	}
	return append(out, cur)
}

// GenerateCPS — генерирует CPS-цепочки I1..I5 для заданного протокола.
// withExtra — включать I2..I5 (аналог cps5=1 в репо).
func GenerateCPS(protocol string, withExtra bool) map[string]string {
	res := map[string]string{}
	switch protocol {
	case CPSStatic:
		res["I1"] = GenerateStaticCPS()
	case CPSSIP:
		i1, i2 := GenerateSipCpsPair()
		res["I1"] = i1
		if withExtra {
			res["I2"] = i2
		}
	case CPSSTUN:
		res["I1"] = GenerateStunCPS()
	case CPSDNS:
		res["I1"] = GenerateDNSTemplate()
	case CPSQUIC:
		res["I1"] = GenerateQUICInitial()
	case CPSDTLS:
		res["I1"] = GenerateDTLSClientHello()
	}
	if withExtra && protocol != CPSSIP {
		i2, i3, i4, i5 := GenerateI2I5()
		res["I2"] = i2
		res["I3"] = i3
		res["I4"] = i4
		res["I5"] = i5
	}
	return res
}

// --- Вспомогательные функции ---

// crc32IEEE — CRC32 (IEEE 802.3), для STUN FINGERPRINT (RFC 5389).
func crc32IEEE(data []byte) uint32 {
	const poly = 0x04C11DB7
	var crc uint32 = 0xFFFFFFFF
	for _, b := range data {
		crc ^= uint32(b)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ poly
			} else {
				crc >>= 1
			}
		}
	}
	return crc ^ 0xFFFFFFFF
}

// randN — случайное целое в [a, b] (crypto/rand).
func randN(a, b int) int {
	if a >= b {
		return a
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(b-a+1)))
	if err != nil {
		return a
	}
	return a + int(v.Int64())
}

// randRange — случайное [0, n).
func randRange(n int) int {
	return randN(0, n-1)
}

// toHex — строка → hex-пары.
func toHex(s string) string {
	const hex = "0123456789abcdef"
	out := make([]byte, 0, len(s)*2)
	for i := 0; i < len(s); i++ {
		c := s[i]
		out = append(out, hex[c>>4], hex[c&0xf])
	}
	return string(out)
}

// toHexBytes — []byte → hex.
func toHexBytes(b []byte) string {
	const hex = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, c := range b {
		out = append(out, hex[c>>4], hex[c&0xf])
	}
	return string(out)
}

// joinCRLF — join with CRLF line endings (SIP).
func joinCRLF(lines []string) string {
	out := ""
	for i, line := range lines {
		if i > 0 {
			out += "\r\n"
		}
		out += line
	}
	return out
}
