# Session: Source discovery & expansion — 2026-12-07

**Scope:** Обширный поиск новых источников подписок для `configs/sources.yaml`, верификация и добавление.
**Result:** `sources.yaml`: 191 → **217** источников, все `enabled: true`. `go build` ✓.

## Context

- Пользователь: «поищи в интернете такие подписки, которых нет в sources», затем «сделай более обширный поиск», затем «добавляй вообще всё, программа писалась именно под такое».
- Ограничение среды: GitHub core API резал соединение по IP (rate limit). Решение — скачивать архивы через `codeload.github.com` (tar.gz) и проверять raw-URL, а не ходить в API.

## Методология поиска (реализовано вручную, алгоритмично)

1. **Поиск кандидатов** — GitHub Search API по ключевикам (`vless`, `v2ray free`, `vpn configs russia`, `hysteria2 auto-update`), `sort=pushed`.
2. **Список файлов** — `git/trees/<branch>?recursive=1` (ветки main/master, fallback).
3. **Проба файлов** — `codeload.github.com/<repo>/tar.gz/...` → распаковка → `*.txt`/`*.sub`.
4. **Сниффинг** — подсчёт валидных строк `^vless://|^vmess://|^ss://|^trojan://|^hysteria2://|^tuic://|^naive://` (в т.ч. через base64-декодер).
5. **Живость** — метка «Обновлено …» в файле / `pushed_at` репо.
6. **Верификация raw-URL** — `curl -w %{http_code}` для каждого кандидата перед записью в YAML (все 26 → HTTP 200).

## Добавленные источники (26)

| name | URL | Объём | Протоколы |
|---|---|---|---|
| mahankenway_mix | MahanKenway/Freedom-V2Ray `configs/mix.txt` | большой | VLESS/VMess/SS |
| mahankenway_vless | …/`configs/vless.txt` | большой | VLESS |
| mahankenway_ss | …/`configs/ss.txt` | большой | SS |
| duke_mehdi_all | DukeMehdi/FreeList-V2ray-Configs `Configs/All-DukeMehdi-Configs.txt` | большой | mix |
| cheburnet | JeBance/CheburNet `cheburnet.txt` (gh-pages) | — | mix |
| morpheusadam_all | morpheusadam/v2ray-config `subs/bundles/all.txt` | ~70k | mix |
| vorz1k_v2box | vorz1k/v2box `supreme_vpns_1.txt` | — | mix |
| hotdrify_subs | HotDrify/drifyconfigs `subscribes/subs.txt` | — | mix |
| gfpcom_vless | gfpcom/free-proxy-list `sources/vless.txt` | — | VLESS |
| mrvcoder_iran | mrvcoder/V2rayCollector `vless_iran.txt` | — | VLESS |
| surfboard_eternity | Surfboardv2ray/v2ray-worker-sub `Eternity.txt` | — | mix |
| aviamasters_all | aviamastersgh/vpn-free-russia `all_configs.txt` | 12203 | VLESS/Reality, Hy2, VMess, Trojan, SS, TUIC |
| aviamasters_verified | …/`verified_configs.txt` | 500 (проверенные) | те же |
| aviamasters_ru | …/`ru_configs.txt` | RU-подмножество | те же |
| histeenn_sub | histeenn/VLESS-PO-GRIBI `deploy/sub.txt` | 3584 | VLESS |
| solispirit_all | SoliSpirit/v2ray-configs `all_configs.txt` | 12667 | SS/SSR/VMess/Trojan, по странам |
| aliilapro_sub | ALIILAPRO/v2rayNG-Config `sub.txt` | 5363 (base64) | VLESS/Reality + mix |
| itsyebekhe_psg | itsyebekhe/PSG `config.txt` | 295 | VLESS |
| chsergey_universal | chsergey80/vless_wl `vless_universal.txt` | 963 | VLESS (RU whitelist) |
| chsergey_lite | …/`vless_lite.txt` | — | VLESS |
| mehrtat_vless | mehrtat/vless-collector `vless.txt` | 77 | VLESS Reality |
| alirewa_sub1 | Alirewa/V2ray-Configs `sub1.txt` | ~100 (base64) | Trojan |
| alirewa_sub2 | …/`sub2.txt` | ~100 (base64) | VLESS Reality |
| alirewa_sub3 | …/`sub3.txt` | ~100 (base64) | VLESS WS |
| twenty6info_vless | 26info/vless-proxy-list `working-proxies.txt` | мало | VLESS (чекер) |
| mairkun_all | Mai-kun/vless-sub-hub `docs/sub/all_raw.txt` | — | mix |

### Пропущены (мёртвые, HTTP 404 на обеих ветках)
- `Pawdroid/Free-servers/working-proxies.txt`
- `crossxx-labs/free-proxy/sub.txt`

## Валидация
- `python yaml.safe_load(configs/sources.yaml)` → 217 источников, 217 enabled.
- `go build ./internal/...` → OK.
- base64-подписки (`Alirewa` sub1-3, `ALIILAPRO`) парсятся существующим `fetcher.decodeSubscription` (base64.Std/RawStd) — **правки кода не потребовались**.

## Будущая автоматизация (обсуждено, не реализовано)

Пайплайн `cmd/source-finder` (Go, без внешних зависимостей):
1. GitHub Search API по ключевикам, `sort=pushed`.
2. Фильтр кандидатов (pushed_at/звёзды) → tree → `.txt`/`.sub` → probe raw URL.
3. Сниффинг: HTTP 200 + декод (raw/base64 через `decodeSubscription`) + счёт валидных нод.
4. Фильтр: нод > порога, свежее, нет в текущем `sources.yaml` (дедуп по URL/файпринт).
5. Вывод: `--dry-run` (печать) / `--apply` (дописать в `sources.yaml`).

**Ограничения:** нужен `GITHUB_TOKEN` (env) — без него Search = 10 req/мин + IP-бан core API (что и произошло). Предпочтение авто-коллекторам (бот/Actions, частота коммитов в `*.txt`). Интеграция: `go run ./cmd/source-finder` или расписание (GitHub Actions / Task Scheduler) → PR.

## Итог для пользователя
- Добавлено **26 источников** (всего 217), все проверены по HTTP 200 и влезают в парсер.
- Код не менялся — только `configs/sources.yaml`.
- Следующий шаг по желанию: `cmd/source-finder` с `--dry-run`.

## 2026-12-07: Два режима проверки + система весов источников

### Что добавлено
- **Система весов источников** (`internal/fetcher/weights.go`):
  - `SourceMap` — атрибуция каждой ноды к источнику через fingerprint (host:port).
  - `WeightStore` — персистентные веса в `data/source_weights.json`:
    - `SuccessFactor` (1.01) — домножается на каждую рабочую ноду (w × 1.01^Alive);
    - `FailFactor` (0.7) — если ни одна не прошла;
    - `UnavailableFactor` (0.2) — если источник был недоступен.
  - Факторы настраиваются в `settings.yaml → weights`.
- **Два режима проверки**: `full` (текущий) и `light` — в GUI добавлены радиокнопки.
- **Лёгкий режим**: параметр `light_min_per_service` (по умолчанию 5) — проверка
  останавливается, когда по каждому включённому сервису найдено ≥ N живых нод.
- **GUI**:
  - Общий прогрессбар (сверху) + примерное время ожидания (ETA).
  - Панель "Детали прогресса" скрыта под стрелкой.
  - Панель "Настройки конвейера" скрыта под стрелкой.
  - Поле "Таймаут TCP (мс)" добавлено.
  - Радиокнопки "Лёгкий / Полный" + поле "Лёгкий: мин. нод на сервис".
- **Папка output** разделена: `output/full/` и `output/light/` (вместо единого `output/subscriptions/`).
- **share_server** (PowerShell) теперь раздаёт именно папку `output/` (корень проекта больше не раздаётся).
- **`configs/settings.yaml`** дополнен блоком `weights`, `check_mode`, `light_min_per_service`.

### Файлы изменённые
- `internal/fetcher/weights.go` (новый)
- `internal/fetcher/weights_test.go` (новый)
- `internal/fetcher/fetcher.go` — добавлен `filepath` import, `srcMap` в Fetcher, `LoadWeights` + `OrderSources` вызов в StreamFetch.
- `internal/config/config.go` — `WeightsSettings`, `CheckMode`, `LightMinPerService`, `IsLightMode()`, `SubscriptionsDir()`, `EffectiveLightTarget()`.
- `internal/config/sorces.go` — `LoadSources` без изменений (веса хранятся в `WeightStore`, а не в `Source`).
- `internal/processor/dedup.go` — `FingerprintLine()` (package-level).
- `internal/core/pipeline/engine.go` — `srcMap` в Engine, `scoreAndApplyWeights()`, `recordResults()`, `lightCutoff()`, `checkCtx/checkCancel`, `SubscriptionsDir()`.
- `internal/gui/gui.go` — новые UI-элементы, `PipeData` расширен, `handleBackendStart`/`updateUIFields` обновлены, `updateProgress` → общий прогресс + ETA.
- `cmd/vpn-manager/share_server.ps1` — `$ShareDir` теперь `output/`, URL подписки `http://IP:8000/subscriptions/`.
- `configs/settings.yaml` — новые ключи.

### Проверка
- `go build ./...` ✓
- `go vet ./...` ✓
- `go test ./...` ✓ (включая новые тесты весов)
- `gofmt -l` (только на собственных файлах) ✓
- `graphify update .` ✓
- `vpn-manager.exe` пересобран в корень (16 MB).
- **GUI**: панель настроек превращена во вкладки (КОНВЕЙЕР / РЕЖИМ / СЕРВИСЫ / СЕРВЕР), размер окна увеличен до 560×720.

## 2026-12-07: Редизайн общего конвейера — фиксированные банды + динамический SharedPool

### 1. Общий прогресс по бандам 10/10/20/70
- `internal/gui/gui.go` — общий прогресс больше не равновзвешенная сумма фракций, а **банды**:
  - `FETCHER` → 10%
  - `PROCESSOR` → 10%
  - `TCP CHECK` → 20%
  - `DEEP CHECK` → 70%
- Стадия `COLLECTOR / PROCESSOR / PARSER` переименована в **`PROCESSOR`** (в GUI).

### 2. Динамический SharedPool (общий семафор для TCP + DEEP)
- **`internal/checker/deep/pool.go`** (новый):
  - `SharedPool` — семафор с динамической capacity.
  - `Acquire(ctx)` — блокирует, если слотов не хватает; если `ctx` — возвращает `ctx.Err()`.
  - `Put()` — освобождает слот.
  - `Add(n)` — увеличивает capacity на `n` (при завершении TCP-этапа).
- **`internal/checker/deep/deep.go`** — `StreamDeepCheck` принимает опциональный `pool *SharedPool`; воркеры вызывают `pool.Acquire(ctx)` перед `AdvancedCheck` и `pool.Put()` после.
- **`internal/checker/deep/stream_layers.go`** — `StreamTCPCheck` принимает опциональный `pool *SharedPool`; воркеры вызывают `pool.Acquire(ctx)` перед `TCPCheck` и `pool.Put()` после.
- **`internal/core/pipeline/engine.go`** — создаёт `SharedPool(max(TCP, DEEP))`; при завершении TCP-стадии слоты освобождаются через `pool.Add(tcpWorkers)`.

### Тесты
- `internal/checker/deep/pool_test.go` — 3 теста (Basic, AddExpands, ZeroCapacity) ✓.

### Проверка
- `go build ./...` ✓
- `go vet ./internal/checker/deep/ ./internal/gui/ ./internal/core/pipeline/` ✓
- `go test ./internal/checker/deep/` ✓
- `vpn-manager.exe` пересобран.
- `graphify update .` ✓

## Дерево подписок: пер-сервисные файлы в подпапках (2026-12-08)

Структура `output/full/` (и `output/light/`):
```
output/full/
├── all.txt / all_home.txt / all_mobile.txt
├── current.txt / current_home.txt / current_mobile.txt
├── stable.txt / stable_home.txt / stable_mobile.txt
├── tv.txt
└── services/
    ├── youtube/
    │   ├── all.txt / all_home.txt / all_mobile.txt
    │   ├── current.txt / current_home.txt / current_mobile.txt
    │   └── stable.txt / stable_home.txt / stable_mobile.txt
    └── <svc>/ ...
```
Изменения в `internal/checker/output/consumer.go`:
- per-service записи идут в `services/<svc>/` (writeResultPool/writeNodePool/writeHistoryPool с svcDir);
- `rebuildUnionFiles`: union по сервисам читает `services/<svc>/<class>_home|_mobile.txt` и пишет `services/<svc>/<class>.txt`;
- корневые union'ы (`all/current/stable.txt`, `tv.txt`) и `<class>_<mode>.txt` без сервиса — без изменений;
- `writeLines` получил MkdirAll страховку.
URL подписки на сервис: `http://IP:8000/full/services/youtube/all.txt`.
