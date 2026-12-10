// Package awg генерирует конфиги AmneziaWG 2.0-3.x (WARP-safe профили)
// для проверки: комбинации DNS, CPS (Custom Signature Packets),
// pre-handshake junk-пакеты, endpoint и UDP-порты.
//
// Адаптировано из репо https://github.com/HereIamGosu/amnezia-config-gen:
//   - WARP-CPS бинарные payload'ы (warpCpsPayloads.js) — проверенные пулы;
//   - SIP CPS-пара (generateSipCpsPair) — рандомизированный SIP INVITE;
//   - STUN Binding Request (cpsGenerator.js) — с CRC32 FINGERPRINT;
//   - DNS response-шаблон (cps/dns.js);
//   - I2..I5 extra packets (cpsExtraPackets.js) — b/r/t цепочки;
//   - AWG 3.x timings defaults (profiles.js): RekeyAfterTime 100-120 и т.д.
//
// WARP-регистрация (Cloudflare API) НЕ используется: Endpoint и ключи
// берутся из настроек (endpoint + udp-порты), что достаточно для проверки
// доступности UDP-порта и работы DPS-обхода.
package awg
