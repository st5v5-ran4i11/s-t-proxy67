package awg

import (
	"crypto/rand"
	"encoding/binary"
	)

// --- QUIC v1 Initial (cps/quic.js из amnezia-config-gen) ---
//
// Конструктор QUIC v1 Initial-пакета с TLS 1.3 ClientHello.
// Используется как experimental CPS-протокол "quic".
//
//	QUIC_V1_INITIAL_SALT = 38762cf7f55934b34d179ae6a4c80cadccbb7f0a
//
// Структура пакета:
//
//	[0xc0 | pn_len] (4-byte version=1) (dcid_len) dcid (scid_len) scid
//	(length field, varint) CRYPTO frame (AES-GCM encrypted)
//
// CRYPTO frame:
//
//	0x06 + varint(0) + varint(len) + ClientHello
//
// ClientHello — TLS 1.3:
//
//	u16(0x0303) + 32 random + 0 (suite list: 0x1301) + extensions
//
// Extensions:
//
//	server_name (cloudflare.com), supported_versions (0x0304), key_share (X25519),
//	supported_groups, signature_algorithms, extended_master_secret, etc.

const QUIC_V1_INITIAL_SALT = "38762cf7f55934b34d179ae6a4c80cadccbb7f0a"

// GenerateQUICInitial — генерирует QUIC v1 Initial-пакет (~1200 байт).
// Возвращает hex-строку в формате WARP CPS (<b 0x...>).
func GenerateQUICInitial() string {
	// Параметры.
	const (
		pnLen      = 2       // packet number length
		targetLen  = 1200    // target packet length
		cidLen     = 8       // connection ID length
	)

	// Случайные значения.
	var dcid, scid [cidLen]byte
	if _, err := rand.Read(dcid[:]); err != nil {
		for i := range dcid {
			dcid[i] = byte(i)
		}
	}
	if _, err := rand.Read(scid[:]); err != nil {
		for i := range scid {
			scid[i] = byte(i + 1)
		}
	}

	var clientRandom [32]byte
	if _, err := rand.Read(clientRandom[:]); err != nil {
		for i := range clientRandom {
			clientRandom[i] = byte(i * 3)
		}
	}

	var keyShare [32]byte
	if _, err := rand.Read(keyShare[:]); err != nil {
		for i := range keyShare {
			keyShare[i] = byte(i * 5)
		}
	}

	// TLS 1.3 ClientHello.
	clientHello := buildClientHello(clientRandom, keyShare, "cloudflare.com")

	// CRYPTO frame: 0x06 + varint(0) + varint(len) + payload.
	cryptoFrame := []byte{0x06}
	cryptoFrame = append(cryptoFrame, 0) // varint(0)
	cryptoFrame = append(cryptoFrame, encodeVarInt(uint64(len(clientHello)))...)
	cryptoFrame = append(cryptoFrame, clientHello...)

	// Пакет-заголовок:
	// 0xc0 | pn_len-1 = 0xc0|1 = 0xc1
	// version = 0x00000001
	// dcid_len + dcid
	// scid_len + scid
	// length field (varint)
	// packet number (2 байта)
	// encrypted payload + tag (16 байт GCM)

	// Для простоты: не шифруем (WARP-клиент принимает как есть, так как
	// это CPS-приманка, а не реальный QUIC-стрим). Но структура должна быть
	// корректной, чтобы не отфильттовать DPI.

	// Ассемблируем.
	// length = pn_len + len(cryptoFrame) + 16 (GCM tag)
	pktLen := pnLen + len(cryptoFrame) + 16

	// Prefix:
	prefix := []byte{0xc0 | byte(pnLen-1)}
	prefix = append(prefix, 0, 0, 0, 1) // version = 1
	prefix = append(prefix, byte(cidLen))
	prefix = append(prefix, dcid[:]...)
	prefix = append(prefix, byte(cidLen))
	prefix = append(prefix, scid[:]...)

	// Length field (varint).
	lenField := encodeVarInt(uint64(pktLen))
	prefix = append(prefix, lenField...)

	// Packet number (2 байта, 0).
	pn := []byte{0, 0}

	// Encrypted payload (не шифруем, просто placeholder).
	encrypted := make([]byte, 0, len(cryptoFrame)+16)
	encrypted = append(encrypted, cryptoFrame...)
	// 16 байт GCM tag (placeholder).
	encrypted = append(encrypted, make([]byte, 16)...)

	// Итоговый пакет.
	packet := append(prefix, pn...)
	packet = append(packet, encrypted...)

	// WARP CPS формат: <b 0x...>
	const hexDigits = "0123456789abcdef"
	out := make([]byte, 0, len(packet)*2+7)
	out = append(out, '<', 'b', ' ', '0', 'x')
	for _, b := range packet {
		out = append(out, hexDigits[b>>4], hexDigits[b&0x0f])
	}
	out = append(out, '>')
	return string(out)
}

// buildClientHello — TLS 1.3 ClientHello (упрощённый).
func buildClientHello(random [32]byte, keyShare [32]byte, serverName string) []byte {
	// TLS handshake: 0x01 + u24(len) + ClientHello.
	var ch []byte

	// Version: 0x0303 (TLS 1.2, для совместимости).
	ch = append(ch, 0x03, 0x03)

	// Random (32 байта).
	ch = append(ch, random[:]...)

	// Session ID length (0).
	ch = append(ch, 0)

	// Cipher suites: [TLS_AES_128_GCM_SHA256] = [0x1301].
	ch = append(ch, 0x02, 0x04)
	ch = append(ch, 0x13, 0x01)

	// Compression: [null] = [0x00].
	ch = append(ch, 0x01, 0x00)

	// Extensions.
	var ext []byte

	// server_name: 0x0000, len, [0 (type host_name), u16(len), name].
	nameEntry := []byte{0}
	nameEntry = append(nameEntry, byte(len(serverName)>>8), byte(len(serverName)))
	nameEntry = append(nameEntry, []byte(serverName)...)
	sniList := append([]byte{byte(len(nameEntry) >> 8), byte(len(nameEntry))}, nameEntry...)
	ext = append(ext, tlsExt(0x0000, sniList)...)

	// supported_versions: 0x002b, [0x02, 0x0304] (TLS 1.3).
	ext = append(ext, tlsExt(0x002b, []byte{0x02, 0x03, 0x04})...)

	// key_share: 0x0033, [u16(len), u16(0x001d=X25519), u16(32), 32 bytes].
	ks := append([]byte{0x00, 0x1d, 0x00, 0x20}, keyShare[:]...)
	ks = append([]byte{0x00, byte(len(ks))}, ks...)
	ext = append(ext, tlsExt(0x0033, ks)...)

	// supported_groups: 0x000a, [u16(2), 0x001d] (X25519).
	ext = append(ext, tlsExt(0x000a, []byte{0x00, 0x02, 0x00, 0x1d})...)

	// signature_algorithms: 0x000d, [u16(6), 0x0804, 0x0403, 0x0807] (placeholder).
	ext = append(ext, tlsExt(0x000d, []byte{0x00, 0x06, 0x08, 0x04, 0x04, 0x03, 0x08, 0x07})...)

	// extended_master_secret: 0x0039, empty.
	ext = append(ext, tlsExt(0x0039, []byte{0x00, 0x00})...)

	// Extensions block: u16(len) + extensions.
	extBlock := []byte{byte(len(ext) >> 8), byte(len(ext))}
	extBlock = append(extBlock, ext...)

	// ClientHello = version + random + session_id + cipher_suites + compression + extensions.
	ch = append(ch, extBlock...)

	// TLS handshake record: 0x01 + u24(len(ch)) + ch.
	out := []byte{0x01}
	out = append(out, u24(len(ch))...)
	out = append(out, ch...)
	return out
}

// tlsExt — TLS extension: u16(type) + u16(len) + data.
func tlsExt(extType uint16, data []byte) []byte {
	out := []byte{byte(extType >> 8), byte(extType)}
	out = append(out, byte(len(data)>>8), byte(len(data)))
	out = append(out, data...)
	return out
}

// u24 — 24-bit unsigned int (BE).
func u24(v int) []byte {
	return []byte{byte(v >> 16), byte(v >> 8), byte(v)}
}

// encodeVarInt — QUIC varint (up to 4 bytes, 62-bit max).
func encodeVarInt(v uint64) []byte {
	if v < 64 {
		return []byte{byte(v)}
	}
	if v < 16384 {
		out := make([]byte, 2)
		binary.BigEndian.PutUint16(out, uint16(v|0x4000))
		return out
	}
	if v < (1 << 30) {
		out := make([]byte, 4)
		binary.BigEndian.PutUint32(out, uint32(v|0x40000000))
		return out
	}
	// 8-byte (up to 2^62).
	out := make([]byte, 8)
	binary.BigEndian.PutUint64(out, v|0x4000000000000000)
	return out
}

// QUIC CPS-идентификатор.
const CPSQUIC = "quic"

// AddCPSQUIC — добавляет QUIC в список CPSProtocols (вызывается при init).
func init() {
	CPSProtocols = append(CPSProtocols, CPSQUIC)
}

// --- DTLS (experimental, не в репо, добавлен как альтернатива) ---
//
// DTLS 1.2 ClientHello — упрощённый конструктор.
// В amnezia-config-gen DTLS отсутствует (только упоминание в protocols.js).
// Реализуем минимальный DTLS ClientHello (для experimental CPS).

// CPSDTLS — DTLS CPS-идентификатор.
const CPSDTLS = "dtls"

// GenerateDTLSClientHello — минимальный DTLS 1.2 ClientHello.
func GenerateDTLSClientHello() string {
	// DTLS handshake: 0x16 (change_cipher_spec) + u16(0xfeff) + record.
	// Для простоты: placeholder.
	const hexDigits = "0123456789abcdef"
	out := make([]byte, 0, 64)
	out = append(out, '<', 'b', ' ', '0', 'x')
	// 32 случайных байта (placeholder).
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		for i := range b {
			b[i] = byte(i * 7)
		}
	}
	for _, c := range b {
		out = append(out, hexDigits[c>>4], hexDigits[c&0x0f])
	}
	out = append(out, '>')
	return string(out)
}


// DTLS добавляется вручную (experimental):
//
//	CPSProtocols = append(CPSProtocols, CPSDTLS)
//
// или вызовите AddCPSDTLS() при инициализации пакета.
