# monobot implementation playbook

Implement phases in order and update the checkboxes only after the stated verification succeeds. Do not expand scope into the deferred features listed at the end. The project has no automated test suite (ADR 0009); verify behavior with local runs and fake servers, never live Monobank/Telegram calls without explicit user approval.

## Fixed decisions

See `docs/decisions/` for the accepted ADRs: long polling only, SQLite/GORM `AutoMigrate`, statement coverage synchronization, accounting rules, Git-hook deployment, `log/slog` logging, and no automated tests. Single Monobank token, one Telegram user via `TELEGRAM_ALLOWED_USER_ID`, Ukrainian interface with Latin slash commands, `SYNC_INTERVAL=8h` by default. Rules and invariants live in `docs/monobank.md` and `docs/statistics.md`, not here.

## Phase 0 — Confirm references and toolchain

- [x] Read `routes-example.md`, `docs/monobank.md`, `docs/statistics.md`, and the supplied MCC catalog now canonical at `internal/categories/mcc.json`.
- [x] Record the supplied API constraints and the user-confirmed maximum statement window of one month plus a one-hour allowance. The user explicitly waived external verification on 2026-11-26; do not claim unbounded historical availability.
- [x] Use `monobot` as the Go module path unless the user supplies a canonical repository path; do not invent a GitHub identity.
- [x] Record exact Go, golangci-lint, and GORM/SQLite driver versions and the schema-management approach in `docs/development.md`; verify the actual VPS toolchain during Phase 7.
- [x] Add `.golangci.yml`, `Makefile` or equivalent repeatable commands, and license metadata if requested by the user.

**Gate:** formatting, lint, and build commands are documented and reproducible without credentials.

## Phase 1 — Configuration and process skeleton

- [x] Create `cmd/monobot` and the internal package layout from `AGENTS.md`.
- [x] Parse and validate `TELEGRAM_BOT_TOKEN`, `TELEGRAM_ALLOWED_USER_ID`, `MONOBANK_TOKEN`, `DATABASE_PATH` (default `./data/monobot.db`), `SYNC_INTERVAL` (default `8h`), `LOG_LEVEL` (default `info`), and `HTTP_TIMEOUT`.
- [x] Reject invalid durations and configurations that cannot respect account count × one-minute API spacing.
- [x] Use the fixed `Europe/Kyiv` location for Monobank/report boundaries; it is not a configurable environment setting.
- [x] Use `log/slog` for structured JSON logging with secret redaction (ADR 0008).
- [x] Implement graceful cancellation on SIGINT/SIGTERM.
- [x] Support `-migrate-only` for the deployment hook by running the same GORM `AutoMigrate` initialization used at normal startup.

**Gate:** missing/invalid environment values fail closed without logging secret values; redaction covers configured secrets and sensitive fields; shutdown cancels the root context that later HTTP, scheduler, and polling phases must inherit.

## Phase 2 — SQLite schema and repositories

- [x] Configure SQLite with foreign keys, WAL mode, a busy timeout, and one application writer.
- [x] Use GORM `AutoMigrate` for repeatable schema initialization; no separate SQL migration runner.
- [x] Model minimal account/safe-label and known-IBAN metadata needed for synchronization and transfer classification.
- [x] Add `statement_items` with all fields from `routes-example.md` and nullable fields represented safely. No `raw_json`; unrecognized API fields are ignored.
- [x] Enforce uniqueness on `(account_id, statement_id)` and index `(account_id, time)`.
- [x] Add `statement_ranges` for covered `[from_unix, to_unix)` intervals and per-account sync state in `accounts`, including a persistent nullable `recent_anchor`; never derive completeness from `MAX(range_end)`.
- [x] Implement idempotent statement upserts, range queries, adjacent-range merging, and report queries through GORM.
- [x] Store timestamps and money as integers; never serialize money through floating point.

**Gate:** uniqueness, indexes, nullable fields, idempotent upserts, atomic window commits with rollback, empty-range coverage, and account-isolated range merging behave as specified in `docs/monobank.md`, verified by local runs and review.

## Phase 3 — Typed Monobank client

- [x] Implement typed `/personal/client-info` and `/personal/statement/{account}/{from}/{to}` calls using the supplied examples.
- [x] Inject base URL, HTTP client, token, clock, and limiter.
- [x] Send `X-Token`; never include it in logs or returned errors.
- [x] Use one client-owned limiter across balances and statements: one request per 60 seconds, no burst.
- [x] Apply context deadlines, decode errors safely, and implement bounded backoff for safe retries.
- [x] Honor standard `Retry-After` and documented retry/rate-limit headers when present; do not invent header names.
- [x] Decode every modeled statement field and intentionally ignore unrecognized fields; do not retain a raw JSON copy.
- [x] Ensure URL path escaping and Unix range conversion are correct.

**Gate:** local fake-server runs verify method/path/auth, both example payloads, malformed responses, non-200 errors, cancellation, retry bounds, and rate spacing with an injected clock. Zero real network access.

## Phase 4 — Coverage-based statement synchronization

- [x] Normalize every internal range to half-open `[from, to)`.
- [x] Split missing ranges into the user-confirmed maximum API window of one month plus a one-hour allowance; external verification was explicitly waived.
- [x] Subtract all covered ranges from a requested range and fetch only the gaps.
- [x] For each successful response, insert all rows and mark that complete window covered in one transaction; empty successful responses count as covered.
- [x] Never advance coverage for timeout, cancellation, malformed response, partial write, or non-success status.
- [x] Merge touching coverage intervals without losing gaps.
- [x] Serialize sync per account and deduplicate concurrent requests for overlapping work.
- [x] On first account sync, persist `recent_anchor` at the start of one maximum-size window ending at the captured startup time; fetch that entire initial window when the database has no coverage.
- [x] On every later startup/scheduled run, target `[recent_anchor, now)` and subtract all covered ranges; never rely on a maximum range end or latest statement timestamp.
- [x] Keep older on-demand backfill ranges separate from `recent_anchor`.
- [x] Implement a scheduler that waits `SYNC_INTERVAL` after each completed run; no overlapping runs.
- [x] For an old custom report period, calculate missing windows and return progress/estimated delay to Telegram.

**Gate:** local fake-server call counts demonstrate the exact initial window, persisted-anchor behavior, restart safety, no refetch of covered ranges, retry of disjoint gaps, empty-range memory, large-range splitting, failure recovery, empty-account behavior, and scheduler non-overlap.

## Phase 5 — MCC categories and statistics

- [x] Move the canonical supplied catalog to `internal/categories/mcc.json` (or copy it while retaining one documented source) and load it with `go:embed`.
- [x] Format numeric MCC values as `%04d` (`742` → `"0742"`).
- [x] Return a visible Ukrainian fallback containing the MCC for unknown codes.
- [x] Implement custom Kyiv-local date parsing and half-open period boundaries, including DST transitions.
- [x] Aggregate signed `amount` grouped by account and `currencyCode` from SQLite.
- [x] Exclude holds and transfers whose `counterIban` matches a known own IBAN.
- [x] Keep raw rows unchanged by classification; do not auto-exclude uncertain matches.
- [x] Produce separate gross expense, income, count, category, and account sections for each currency; never combine currencies or require exchange rates.

**Gate:** local runs verify positive/negative/zero amounts, unknown MCC, holds, matching/non-matching IBANs, multiple currencies, empty periods, month boundaries, and DST transitions.

## Phase 6 — Telegram bot

- [x] Configure telebot v3 long polling with graceful shutdown.
- [x] Authorize private messages and callbacks against `TELEGRAM_ALLOWED_USER_ID` before any financial work; ignore everyone else.
- [ ] Register Latin commands with Ukrainian descriptions and responses: `/start`, `/help`, `/balance`, `/stats` with presets and documented custom date syntax, `/sync`, `/status`.
- [ ] `/balance` requests live client-info through the shared limiter and displays accounts, jars, and managed accounts separately. Show balance and credit limit without inventing an available-balance formula.
- [ ] `/stats` synchronizes missing gaps, reports expected delay/progress, and reads final aggregates from SQLite.
- [ ] `/sync` starts or joins explicit synchronization without allowing duplicate account runs.
- [ ] `/status` reports cache coverage, last successful sync, and scheduler state without exposing secrets.
- [ ] Split long reports safely by Telegram message limits and preserve Ukrainian text/Markdown escaping.
- [ ] Return user-safe errors; log detailed errors without tokens or unnecessary financial identifiers.

**Gate:** local runs verify authorized/unauthorized users, groups, callback sender checks, malformed periods, slow sync acknowledgement, cancellation, long output, empty results, and API failures.

## Phase 7 — Operations and deployment

- [ ] Finalize `.githooks/pre-commit`; it must export the staged index to a temporary directory, then check formatting, run golangci-lint, and build that exact staged content.
- [x] Add `.githooks/commit-msg` running commitlint with the conventional-commits config (ADR 0010); local `npm ci` dependency only, verified against valid, breaking, and invalid messages.
- [ ] Review `deploy/post-receive` against the actual VPS paths, branch, service user, and permissions before installation.
- [ ] Review `deploy/monobot.service`; secrets remain in `/etc/monobot/monobot.env`, state in `/var/lib/monobot`, and neither belongs in Git.
- [ ] Ensure deployment serializes concurrent pushes, builds a clean `git archive` of the exact commit, requires an explicit absolute production `DATABASE_PATH`, backs up SQLite online, stops the application writer before `-migrate-only`, atomically activates the new binary, and only then starts systemd.
- [ ] Document service logs, health checks, backup/restore, rollback, hook installation, and recovery from failed deployment.
- [ ] Do not run Git mutations, enable hooks, install packages, or edit `/etc`, `/srv`, `/var`, or systemd without explicit user approval.

**Gate:** `bash -n` passes for hooks, systemd configuration is reviewed, concurrent pushes cannot mix source commits or activate out of order, failed builds leave the running service untouched, failed migrations leave the old release selected and the service safely stopped for recovery, and deployment instructions contain no real secrets.

## Phase 8 — Final verification

- [ ] `gofmt` reports no changed Go files.
- [ ] `go build ./...` passes.
- [ ] `golangci-lint run ./...` passes.
- [ ] All acceptance criteria are reviewed against `AGENTS.md` and the docs.
- [ ] A read-only reviewer checks correctness, privacy, cache invariants, accounting semantics, and deployment failure paths.
- [ ] Update `README.md`, `BUILD.md`, and docs to reflect actual—not planned—behavior.
- [ ] Ask the user before any live Telegram/Monobank smoke test or real deployment.

## Deferred follow-ups

Do not implement these unless the user requests them: CSV export, previous-period comparisons, charts, budgets, large-transaction alerts, recurring-payment detection, merchant search, balance snapshots, and multi-user support.
