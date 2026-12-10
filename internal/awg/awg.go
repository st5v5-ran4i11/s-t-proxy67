package awg

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// AWG-режимы (mode из amnezia-config-gen):
//   - "awg2"  — AmneziaWG 2.0 (WARP-safe: S1..S4=0, H1..H4=1..4, MTU=1280);
//   - "awg3"  — AmneziaWG 3.0 (timings: RekeyAfterTime и др., ContentPadding);
//   - "awg31" — AmneziaWG 3.1 (awg3 + VpnProtocolVersion=3.1).
//
// WARP-safe профили используют стандартный WireGuard peer (Cloudflare),
// поэтому AWG-префиксы S1..S4=0 и H1..H4=1,2,3,4.
const (
	ModeAWG2  = "awg2"
	ModeAWG3  = "awg3"
	ModeAWG31 = "awg31"
)

// WARP-safe timings дефолты AWG 3.x (из profiles.js: defaultFor по evidence.js).
var AWG3DefaultTimings = struct {
	RekeyAfterTime       string
	RekeyTimeout         string
	RejectAfterTime      string
	KeepaliveTimeout     string
	MaxHandshakeAttempts string
	ContentPadding       string
	PersistentKeepalive  string
}{
	RekeyAfterTime:       "100-120",
	RekeyTimeout:         "3-7",
	RejectAfterTime:      "150-180",
	KeepaliveTimeout:     "5-15",
	MaxHandshakeAttempts: "15-20",
	ContentPadding:       "10-100",
	PersistentKeepalive:  "25-35",
}

// WARP-разрешённые UDP-порты (README: warpPort один из 2408, 500, 4500, 1701, 880, 8854).
var WARPUDPPorts = []int{2408, 500, 4500, 1701, 880, 8854}

// DefaultWARPHostname — hostname-эндпоинт Cloudflare WARP
// (при lab-режиме репо использует проверенные endpoint-пулы, здесь оставляем
// hostname + ручные IP из настроек).
const DefaultWARPHostname = "engage.cloudflareclient.com"

// --- Рандомизация CPS-цепочек (<b>, <r>, <t>) ---

// randomHexTag — тег <b 0x…> со случайными байтами (как tagB в cpsExtraPackets.js).
func randomHexTag(nMin, nMax int) string {
	n := intN(nMin, nMax)
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand не сломан: возвращаем фиксированную длину, значение не важно для проверки.
		for i := range b {
			b[i] = byte(i * 7)
		}
	}
	return fmt.Sprintf("<b 0x%x>", b)
}

// randomBytesTag — тег <r N> (N случайных байт, регенерируются клиентом на каждый handshake).
func randomBytesTag(nMin, nMax int) string {
	return fmt.Sprintf("<r %d>", intN(nMin, nMax))
}

// timestampTag — тег <t> (unix timestamp, регенерируется клиентом).
const timestampTag = "<t>"

// intN — случайное целое в [a, b] (включительно).
func intN(a, b int) int {
	if a == b {
		return a
	}
	if a > b {
		a, b = b, a
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(b-a+1)))
	if err != nil {
		return a
	}
	return a + int(v.Int64())
}

// --- Шаблоны I2..I5 (cpsExtraPackets.js: TEMPLATES) ---
//
// Разная форма для каждого поля; фиксированные <b> байты — меньшинство пакета:
//
//	I2: <b 4-9>   <t>   <r 48-120>
//	I3: <r 8-24>  <b 2-5> <r 40-96>
//	I4: <t>       <r 24-64> <b 3-7> <r 16-48>
//	I5: <b 6-13>  <r 64-140>
func GenerateI2I5() (I2, I3, I4, I5 string) {
	I2 = randomHexTag(4, 9) + timestampTag + randomBytesTag(48, 120)
	I3 = randomBytesTag(8, 24) + randomHexTag(2, 5) + randomBytesTag(40, 96)
	I4 = timestampTag + randomBytesTag(24, 64) + randomHexTag(3, 7) + randomBytesTag(16, 48)
	I5 = randomHexTag(6, 13) + randomBytesTag(64, 140)
	return
}
