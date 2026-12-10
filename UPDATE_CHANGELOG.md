# Update changelog

## GUI
- Removed the “Прошло дальше” counter from visible stage status strings.
- Hid `RANKING` and `WRITING` from the GUI stage list while leaving their internal work intact.
- Displayed `COLLECTOR`, `PROCESSOR`, and `PARSER` as one row: `COLLECTOR / PROCESSOR / PARSER`.
- The combined row uses PARSER counters rather than summing stage counters, avoiding counting the same node three times; its state reflects the three underlying stages.
- Reduced initial window size from 520×760 to 460×680 and tightened padding; window remains resizable.

## Subscription output
- Added automatic `output/subscriptions/tv.txt` generation from successful general Deep Check results.
- Reuses existing score ordering (score, latency, TCP delay, endpoint), excludes failed results, deduplicates by endpoint fingerprint, and writes up to 100 entries.
- Uses a temporary file and rename for atomic publication; empty successful result produces an empty file.
- The outbound builder now rejects unsupported VLESS/VMess/Trojan transport values instead of silently treating them as plain TCP, so unsupported entries are rejected by Deep Check.

## Sources
- Removed 10 duplicate rows (8 repeated URLs) from the supplied 88-entry source list.
- Added two reachable curated feeds from `morpheusadam/v2ray-config`.
- Details and candidates requiring further verification are in `SOURCE_AUDIT.md`.

## Existing project issue
- Removed duplicate `/tmp/stubs/...` replace directives from `go.mod`; these machine-local paths were not included in the archive and prevented normal builds outside that environment. Module version remains Go 1.26.6.
