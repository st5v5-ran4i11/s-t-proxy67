# Skibidi_toilet_VPN 6.0.0 — refactor

## Architecture
- Added `internal/core/engine` as the runtime owner of the pipeline.
- Added Core events/event bus, pause gate, pipeline/model abstractions, collector, processor and ranking layers.
- Added Windows platform adapters and an LxBox VPN adapter boundary.
- GUI now controls the Engine instead of owning the pipeline callback.

## Pipeline
- Target flow is now `FETCHER -> COLLECTOR -> PROCESSOR -> PARSER -> TCP CHECK -> DEEP CHECK -> RANKING -> WRITING`.
- Removed runtime use of TCP Funnel and TCP Ping as separate stages.
- Removed runtime URLTest/Groups selection logic.
- Fresh nodes stream directly from TCP CHECK into Deep Check.
- Existing `all_home/all_mobile` nodes bypass TCP CHECK and are revalidated by Deep Check.
- The mandatory raw dump round-trip was removed from the main path.

## Progress / control
- Added explicit progress states: WAITING, RUNNING, PAUSED, STALLED, COMPLETED, ERROR.
- Unknown totals no longer become a fake percentage.
- Added cooperative PAUSE/RESUME with a shared gate.
- GUI receives Engine lifecycle events and reads progress snapshots from Core.
- GUI is resizable instead of fixed-size.

## Results
- `ALL` is now cumulative instead of being overwritten by only the current run.
- A node is retained in ALL until its history reaches the configured consecutive-failure tolerance.
- CURRENT remains the result of the current run.
- STABLE is based on history.
- Home/mobile pools remain separate; unsuffixed pools remain unions.

## Ranking / naming
- Moved node scoring/ranking into `internal/core/ranking`.
- Added a separate Resource Ranker abstraction.
- Added deterministic `Node.ID` and `Node.DisplayName`.
- Display names use `[flag]_ISO3 character [TV/toilet]`; unknown country uses `🌐_UNK`.
- Common country-code TLDs are mapped when country can be inferred safely from the hostname; IP-only hosts remain `UNK`.

## LxBox
- Runtime checker path prefers `tools/sing-box-lx/sing-box.exe`.
- Existing LxBox profile remains the Android/runtime configuration reference.
- Core is no longer coupled to a specific Android UI.

## Error audit
- Scanner loops checked for `scanner.Err()`.
- Deep Check now separates stdout and stderr buffers to avoid concurrent writes to one `bytes.Buffer`.
- External process cleanup remains deferred and context-bound.

## Compatibility
- Legacy terminal progress and old helper files are intentionally retained for this migration stage and are no longer part of the main startup path.
- Existing compatibility facades remain where practical.
