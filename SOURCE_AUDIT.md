# Source audit and additions

## Active source list

`configs/sources.yaml` preserves the existing `sources` → `name/type/url/enabled` schema expected by `config.LoadSources`.

- Before deduplication: 88 entries, 78 unique URLs.
- Removed: 10 duplicate entries across 8 repeated URLs.
- Added: 2 distinct URLs from `morpheusadam/v2ray-config`.
- After changes: 80 entries, 80 unique URLs.

The repeated URLs removed were duplicates of the same feed, not distinct repositories:
- `Argh94/Proxy-List` `All_Config.txt` (2 rows)
- `Pawdroid/Free-servers` `sub` (2 rows)
- `mohamadfg-dev/telegram-v2ray-configs-collector` `category/ss.txt` (4 rows)
- `mohamadfg-dev/telegram-v2ray-configs-collector` `category/trojan.txt` (2 rows)
- `mohamadfg-dev/telegram-v2ray-configs-collector` `category/vmess.txt` (2 rows)
- `mohamadfg-dev/telegram-v2ray-configs-collector` `category/ws.txt` (2 rows)
- `ShatakVPN/ConfigForge-V2Ray` `configs/all.txt` (2 rows)
- `acymz/AutoVPN` `data/V2.txt` (2 rows)

## Newly added feeds

| Name | Direct URL | Status | Notes |
|---|---|---|---|
| `morpheusadam_best_bundle` | `https://raw.githubusercontent.com/morpheusadam/v2ray-config/main/subs/bundles/best.txt` | Direct URL opened successfully (2026-09-27) | Plain URI lines; curated bundle advertised as daily rebuilt and checked by upstream. |
| `morpheusadam_mini_bundle` | `https://raw.githubusercontent.com/morpheusadam/v2ray-config/main/subs/bundles/mini.txt` | Direct URL opened successfully (2026-09-27) | Small curated bundle; 100-node file according to upstream. |

Upstream lists VLESS, VMess, Trojan, Shadowsocks, Hysteria2 and TUIC. The project parser recognizes the core URI families. The feed sample also contains an `xhttp` transport entry, which this project does not currently implement. To prevent silently treating unsupported transports as plain TCP, the outbound builder now rejects unsupported VLESS/VMess/Trojan transports; such entries fail Deep Check and cannot enter `tv.txt`. No full live node-by-node LxBox Deep Check was run here; source availability is not a guarantee that every node works.

## Researched but not added

- `VovaplusEXP/p-configs`: active-looking auto-updated multi-protocol lists; exact direct raw file locations and payload compatibility were not independently checked in this pass.
- `gfpcom/free-proxy-list`: very large protocol-specific catalog, but mixes HTTP/SOCKS/SSR and other types outside the project's main URI parser; excluded from the active list pending protocol and size filtering.
- `RezFlare/Main-Collector`: reports tested protocol feeds, but individual direct feed URLs and current payloads were not verified.
- `0xRadikal/Free-v2ray-Configs`, `MatinGhanbari/v2ray-configs`, and `anonymouskeys/Free-configs-` were already present in the supplied list, so no additional rows were added for them.
