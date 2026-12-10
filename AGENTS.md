
# AGENTS.md — Skibidi_toilet_VPN (Go) — instructions for Qwen3.5-2B-Q8

Read this first. Follow exactly. Keep answers short.

## Project facts (verified 2026-11-26)
- Go 1.26.6, module `github.com/st5v5-ran4i11/Skibidi_toilet_VPN`. NOT a git repository — never run git commands.
- Entry: `cmd/vpn-manager/main.go`; GUI binary `vpn-manager.exe` (webview, see `tools/sing-box-lx`).
- Deps: `webview/webview_go`, `go.uber.org/zap`, `gopkg.in/yaml.v3`, `stretchr/testify` (tests in `internal/checker/*_test.go` only).
- Layout: `internal/{checker,config,fetcher,gui,logger,model,platform,processor,progress,vpn}` and `internal/core/{collector,control,engine,events,model,naming,pipeline,platform,processor,ranking}`.
- `go build ./...` and `go vet ./...` pass on this machine (Windows, cgo).

## Core objects (do not re-discover; use graphify instead)
| Node | File:line | Role |
|---|---|---|
| `NodeInfo` | `internal/model/node.go:5` | a proxy node; most-referenced type (36 edges) |
| `Manager` | `internal/progress/manager.go:36` | progress tracking (34 edges) |
| `PipelineConsumer()` | `internal/checker/consumer.go:35` | consumes check results, writes TV pool (32 edges) |
| `Engine` | `internal/core/engine/engine.go:64` | runs checks, routes events (22 edges) |
| `FinalResult` | `internal/model/node.go:33` | check output |
| `NewConcurrentDedup()` | `internal/processor/dedup.go:20` | dedup of node infos |

## Workflow for every task
1. Ask the graph, not grep:
   - `graphify explain "<Symbol>"` — what it is + neighbours
   - `graphify path "<A>" "<B>"` — call path between symbols
   - `graphify affected "<Symbol>" --depth 1` — what a change breaks
   - `graphify query "<english keywords>" --depth 2 --budget 800` — keyword BFS
   - `graphify god-nodes --top 10` — architectural hubs
   - ENGLISH identifiers only; Russian keywords return "No matching nodes found".
   - If graphify is missing/broken: run `graphify update .` once; it is AST-only, no API key.
2. Read only the files/lines the graph named.
3. Edit one file at a time (edit tool, targeted replacement; never whole-file rewrites).
4. Verify, in order: `go build ./...`, then `go vet ./...`, then `go test ./...` (from project root).
5. Auto-refresh the graph (fast, incremental, no LLM): `graphify update .`
6. Reply: what changed + build/test result. One short paragraph.

## Graph auto-refresh policy
- After every `.go` edit: `graphify update .`
- After deleting/renaming code: `graphify update . --force`
- Regenerate report only: `graphify cluster-only . --no-label --no-viz`
- Long sessions: run `graphify watch .` in a background terminal (rebuilt on save).
- Outputs live in `graphify-out/` — never edit by hand, never delete.

## web_search
- Use for: Go/library API questions, version behaviour of deps (webview_go, zap, testify), errors not explained by local code.
- Do NOT use for: anything answerable from this repo — ask graphify first.
- Rules: 2–4 varied queries; cite the URL you actually read; never invent URLs or API names; a claim about library behaviour must be confirmed in installed source or a passing local test, otherwise mark it unverified.
- Offline fallback: if web_search fails, say "offline" and continue from graph + source; do not guess.

## Skills
- graphify — structure/architecture questions (preferred, installed)
- web_search — external facts
- claim-verification — before saying "this is a bug"
- edit-over-write — use edit tool on existing files
- workspace-discovery — first contact with a new repo
- pi-subagents — only when the user asks for delegation

## Rules for this model (Qwen3.5-2B-Q8)
- Never repeat an identical tool call. If a command fails, change it or stop and report.
- Max 3 retries per command, then report the exact error and stop.
- No renaming/moving files unless asked. No "cleanup" of unrelated code.
- Never touch: `*.exe`, `*.dll`, `*.ico`, `data/`, `logs/`, `output/`, `graphify-out/`, `configs/`.
- One behaviour change per edit; keep diffs small.
- Prose to the user in Russian is fine; identifiers and code comments stay English.
- End every task with `go build ./...` + `graphify update .` results.
