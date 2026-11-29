# monobot implementation playbook

This is the main instruction for building the application. Implement phases in order, keep each phase testable, and update the checkboxes only after the stated verification succeeds. Do not expand scope into the deferred features listed at the end.

## Fixed decisions

- Go, telebot v3, Telegram long polling only.
- Single Monobank token and one Telegram user allowed by `TELEGRAM_ALLOWED_USER_ID`.
- GORM `AutoMigrate` manages the SQLite schema at startup and through `-migrate-only`; no separate SQL migration runner.
- Ukrainian interface with Latin slash commands.
- Immutable statement cache plus per-account range coverage.
- Startup gap sync, then an internal non-overlapping scheduler (`SYNC_INTERVAL=8h` by default).
- On-demand gap fetching for older custom report periods.
- Holds and detectable own transfers excluded from finalized statistics.
- Currency totals remain separate.
- Debian VPS push-to-`main` deployment with a server `post-receive` hook.

## Phase 0 — Confirm references and toolchain

- [x] Read `routes-example.md`, `docs/monobank.md`, `docs/statistics.md`, and the supplied `mcc.json`.
- [x] Record the supplied API constraints and the user-confirmed maximum statement window of one month plus a one-hour allowance. The user explicitly waived external verification on 2026-11-26; do not claim unbounded historical availability.
- [x] Use `monobot` as the Go module path unless the user supplies a canonical repository path; do not invent a GitHub identity.
- [x] Select Go 1.26.10 for development and the Debian VPS target. Record exact Go, golangci-lint, GORM/SQLite driver versions, and the schema-management approach in `docs/development.md`; verify the actual VPS toolchain during Phase 7.
- [x] Add `.golangci.yml`, `Makefile` or equivalent repeatable commands, and license metadata if requested by the user.

**Gate:** formatting, lint, test, and build commands are documented and reproducible without credentials.

## Phase 1 — Configuration and process skeleton

- [x] Create `cmd/monobot` and the internal package layout from `AGENTS.md`.
- [x] Parse and validate:
  - `TELEGRAM_BOT_TOKEN`
  - `TELEGRAM_ALLOWED_USER_ID`
  - `MONOBANK_TOKEN`
  - `DATABASE_PATH` (default `./data/monobot.db`)
  - `SYNC_INTERVAL` (Go duration, default `8h`)
  - `LOG_LEVEL` (default `info`)
  - optional explicit HTTP timeout configuration
- [x] Reject invalid durations and configurations that cannot respect account count × one-minute API spacing.
- [x] Use the fixed `Europe/Kyiv` location for Monobank/report boundaries; it is not a configurable environment setting.
- [x] Use Logrus for structured JSON logging with secret redaction.
- [x] Implement graceful cancellation on SIGINT/SIGTERM.
- [x] Support `-migrate-only` for the deployment hook by running the same GORM `AutoMigrate` initialization used at normal startup.

**Gate:** missing/invalid environment values fail closed without logging secret values; shutdown cancels HTTP, scheduler, and polling work. Configuration and cancellation checks remain present, but dedicated redaction checks were dropped during the Logrus migration at user request and must be restored before final verification. HTTP, scheduler, and polling implementations arrive in their later phases and must inherit the root context.

## Phase 2 — SQLite schema and repositories

- [x] Configure SQLite with foreign keys, WAL mode, a busy timeout, and one application writer.
- [x] Use GORM `AutoMigrate` for repeatable schema initialization; no separate SQL migration runner.
- [x] Model minimal account/safe-label and known-IBAN metadata needed for synchronization and transfer classification.
- [x] Add `statement_items` with all fields from `routes-example.md` and nullable fields represented safely. The user explicitly chose not to store `raw_json`; unrecognized API fields are ignored.
- [x] Enforce uniqueness on `(account_id, statement_id)` and index `(account_id, time)`.
- [x] Add `statement_ranges` for covered `[from_unix, to_unix)` intervals, with an account/range index.
- [x] Keep per-account sync state in `accounts`, including a persistent nullable `recent_anchor` and operational status fields; do not derive completeness from `MAX(range_end)`.
- [x] Implement idempotent statement upserts, range queries, adjacent-range merging, and report queries through GORM.
- [x] Store timestamps and money as integers; never serialize money through floating point.

**Gate:** repository tests use temporary SQLite files and prove account-scoped idempotency, large multi-batch inserts, rollback after later-batch and coverage failures (including preservation of existing coverage), account-isolated range merging, empty-range coverage, schema keys/indexes, nullable fields, and concurrent-reader behavior.

## Phase 3 — Typed Monobank client

- [ ] Implement typed `/personal/client-info` and `/personal/statement/{account}/{from}/{to}` calls using the supplied examples as fixtures.
- [ ] Inject base URL, HTTP client, token, clock, and limiter for tests.
- [ ] Send `X-Token`; never include it in logs or returned errors.
- [ ] Use one client-owned limiter across balances and statements: one request per 60 seconds, no burst.
- [ ] Apply context deadlines, decode errors safely, and implement bounded backoff for safe retries.
- [ ] Honor standard `Retry-After` and documented retry/rate-limit headers when present; do not invent header names.
- [ ] Decode every modeled statement field and intentionally ignore unrecognized fields; do not retain a raw JSON copy.
- [ ] Ensure URL path escaping and Unix range conversion are correct.

**Gate:** `httptest` tests verify method/path/auth, both example payloads, malformed responses, non-200 errors, cancellation, retry bounds, rate spacing with a fake clock, and zero real network access.

## Phase 4 — Coverage-based statement synchronization

- [ ] Normalize every internal range to half-open `[from, to)`.
- [ ] Split missing ranges into the user-confirmed maximum API window of one month plus a one-hour allowance; external verification was explicitly waived.
- [ ] Subtract all covered ranges from a requested range and fetch only the gaps.
- [ ] For each successful response, insert all rows and mark that complete window covered in one transaction.
- [ ] Mark empty successful responses covered.
- [ ] Never advance coverage for timeout, cancellation, malformed response, partial write, or non-success status.
- [ ] Merge touching coverage intervals without losing gaps.
- [ ] Serialize sync per account and deduplicate concurrent requests for overlapping work.
- [ ] On first account sync, set `recent_anchor` to the start of one user-confirmed maximum-size window ending at the captured startup time. Fetch that entire initial window when the database has no coverage.
- [ ] On every later startup/scheduled run, target `[recent_anchor, now)` and subtract all covered ranges. This retries disjoint gaps and never relies on a maximum range end or latest statement item timestamp.
- [ ] Keep older on-demand backfill ranges separate from `recent_anchor`; their own requested ranges use the same full gap-subtraction algorithm.
- [ ] Implement a scheduler that waits `SYNC_INTERVAL` after each completed run; default `8h` and no overlapping runs.
- [ ] For an old custom report period, calculate missing windows and return progress/estimated delay to Telegram.

**Gate:** fake-server call counts prove the exact empty-database initial window, persisted-anchor behavior, restart safety, no refetch of contained ranges, retry of disjoint gaps even when a later range exists, gap-only fetching, empty-range memory, large-range splitting, failure recovery, empty-account behavior, and scheduler non-overlap.

## Phase 5 — MCC categories and statistics

- [ ] Move the canonical supplied catalog to `internal/categories/mcc.json` (or copy it while retaining one documented source) and load it with `go:embed`.
- [ ] Format numeric MCC values as `%04d`; test `742 → "0742"` and ordinary codes such as `7997`.
- [ ] Return a visible Ukrainian fallback containing the MCC for unknown codes.
- [ ] Implement custom Kyiv-local date parsing and half-open period boundaries, including DST tests.
- [ ] Aggregate signed `amount` grouped by account and `currencyCode` from SQLite.
- [ ] Exclude holds and transfers whose `counterIban` matches a known own IBAN.
- [ ] Keep raw rows unchanged by classification; do not auto-exclude uncertain matches.
- [ ] Produce separate gross expense, income, count, category, and account sections for each currency.
- [ ] Never combine currencies or require exchange rates.

**Gate:** golden/unit tests cover positive/negative amounts, zero values, unknown MCC, holds, matching/non-matching IBANs, multiple currencies, empty periods, month boundaries, and DST transitions.

## Phase 6 — Telegram bot

- [ ] Configure telebot v3 long polling with graceful shutdown.
- [ ] Authorize private messages and callbacks against `TELEGRAM_ALLOWED_USER_ID` before any financial work; ignore everyone else.
- [ ] Register Latin commands with Ukrainian descriptions and responses:
  - `/start`, `/help`
  - `/balance`
  - `/stats` with presets and documented custom date syntax
  - `/sync`
  - `/status`
- [ ] `/balance` requests live client-info through the shared limiter and displays accounts, jars, and managed accounts separately. Show balance and credit limit without inventing an available-balance formula.
- [ ] `/stats` synchronizes missing gaps, reports expected delay/progress, and reads final aggregates from SQLite.
- [ ] `/sync` starts or joins explicit synchronization without allowing duplicate account runs.
- [ ] `/status` reports cache coverage, last successful sync, and scheduler state without exposing secrets.
- [ ] Split long reports safely by Telegram message limits and preserve Ukrainian text/Markdown escaping.
- [ ] Return user-safe errors; log detailed errors without tokens or unnecessary financial identifiers.

**Gate:** handler tests cover authorized/unauthorized users, groups, callback sender checks, malformed periods, slow sync acknowledgement, cancellation, long output, empty results, and API failures.

## Phase 7 — Operations and deployment

- [ ] Finalize `.githooks/pre-commit`; it must export the staged index to a temporary directory, then check formatting, run golangci-lint, run tests, and build that exact staged content.
- [ ] Review `deploy/post-receive` against the actual VPS paths, branch, service user, and permissions before installation.
- [ ] Review `deploy/monobot.service`; secrets remain in `/etc/monobot/monobot.env`, state in `/var/lib/monobot`, and neither belongs in Git.
- [ ] Ensure deployment serializes concurrent pushes, builds a clean `git archive` of the exact commit, requires an explicit absolute production `DATABASE_PATH`, backs up SQLite online, stops the application writer before `-migrate-only`, atomically activates the new binary, and only then starts systemd.
- [ ] Document service logs, health checks, backup/restore, rollback, hook installation, and recovery from failed deployment.
- [ ] Do not run Git mutations, enable hooks, install packages, or edit `/etc`, `/srv`, `/var`, or systemd without explicit user approval.

**Gate:** `bash -n` passes for hooks, systemd configuration is reviewed, concurrent pushes cannot mix source commits or activate out of order, failed builds leave the running service untouched, failed migrations leave the old release selected and the service safely stopped for recovery, and deployment instructions contain no real secrets.

## Phase 8 — Final verification

- [ ] `gofmt` reports no changed Go files.
- [ ] `go test -race ./...` passes.
- [ ] `go build ./...` passes.
- [ ] `golangci-lint run ./...` passes.
- [ ] All acceptance criteria in `AGENTS.md` are represented by tests where practical.
- [ ] A read-only reviewer checks correctness, privacy, cache invariants, accounting semantics, and deployment failure paths.
- [ ] Update `README.md`, `BUILD.md`, and docs to reflect actual—not planned—behavior.
- [ ] Ask the user before any live Telegram/Monobank smoke test or real deployment.

## Deferred follow-ups

Do not implement these unless the user requests them: CSV export, previous-period comparisons, charts, budgets, large-transaction alerts, recurring-payment detection, merchant search, balance snapshots, and multi-user support.
