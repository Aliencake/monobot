# Development

## Current state

Phases 0–5 are implemented, and Phase 6 has its Telegram transport and authorization middleware. The code validates environment configuration, emits redacted structured JSON logs through `log/slog`, handles SIGINT/SIGTERM, and exposes the intended internal package layout. Storage includes three GORM-managed tables, synchronized writes, WAL readers, account/sync metadata, immutable statement upserts, and atomic range coverage. The typed Monobank client decodes client-info and statement responses, shares a no-burst one-request-per-minute limiter across calls and retries, supports injected HTTP/clock/limiter dependencies, applies per-attempt timeouts, and uses bounded retries. Statement synchronization subtracts all coverage, splits missing gaps into 31-day-plus-one-hour windows, persists recent anchors, serializes and coalesces account work, exposes on-demand progress, and schedules runs after a post-completion delay. The statistics package parses fixed-Kyiv custom periods and builds cached reports with signed-integer gross totals, MCC categories, account and currency sections, report-only exclusions, safe labels, and explicit complete/partial coverage. Telegram uses telebot v3 long polling with root-context cancellation, stop-aware update delivery, and coordinated scheduler shutdown. Global middleware rejects unauthorized, non-private, malformed, and unowned-callback updates before handlers; command handlers and balance formatting remain unimplemented.

Normal mode opens the configured SQLite database, runs GORM `AutoMigrate`, validates the bot through Telegram `getMe`, then runs Telegram long polling alongside Monobank discovery, recent statement synchronization, and the internal scheduler until cancellation. Cancellation interrupts Telegram HTTP requests and polling, signals handler contexts, and stops the scheduler. `-migrate-only` performs the same schema initialization without network calls and exits successfully only when migration succeeds.

## Pinned toolchain and selected dependencies

| Component | Version or policy |
| --- | --- |
| Go module language version | `1.26.10` (`go.mod`) |
| Development Go toolchain | `go1.26.10-X:nodwarf5`, `linux/arm64` |
| Debian VPS Go target | Go `1.26.10` or newer compatible release; install and verify the exact toolchain during Phase 7 |
| golangci-lint | `v2.15.0`, installed with `go install` into Go's default binary directory |
| Logging | Standard-library `log/slog` with JSON formatting and a security-specific redacting handler (ADR 0008) |
| Telegram transport | `gopkg.in/telebot.v3 v3.3.8`; stop-aware long polling, no public listener |
| Build commands | GNU Make `4.4.1` used in development; see `Makefile` |
| Commit messages | `@commitlint/cli` and `@commitlint/config-conventional` `21.3.0` (exact pins in `package.json`); conventional commits via `.githooks/commit-msg`, development only |
| GORM | `gorm.io/gorm v1.31.2`; models and `AutoMigrate` schema initialization |
| GORM SQLite driver | `gorm.io/driver/sqlite v1.6.0`; CGO required |
| SQLite driver | `github.com/mattn/go-sqlite3 v1.14.22` through the GORM driver |
| Rate limiter | `golang.org/x/time/rate v0.16.0`; explicit-time reservations with the injected Monobank clock (ADR 0011) |

No VPS was accessed during Phase 0. The deployment documentation still requires reviewing and installing the recorded toolchain on the actual VPS with explicit approval.

The SQLite CLI is not installed in the current development environment. It is required for operational backup procedures later, not for local development runs; install it only with user approval.

## Prerequisites

- Git.
- Go `1.26.10` or newer, matching the `go.mod` language requirement.
- `make` for the repeatable commands.
- Node.js and npm for the development-only commitlint hook (`22.x` used in development). Not needed to build or deploy the Go binary.
- CGO build tools required by the GORM SQLite driver (`gcc`/`build-essential` on Debian).
- SQLite CLI for local inspection and operational backups in the database/deployment phases.
- No real credentials for local runs or verification.

Do not install global tools or Debian packages automatically. Ask the user before installation and update the version table when a selection changes.

## Local setup

Install the pinned linter using the standard Go tool workflow:

```sh
make tools
```

Go installs the executable into `GOBIN` when that variable is set, otherwise into `$(go env GOPATH)/bin`. Ensure that directory is on `PATH`; with the default empty `GOBIN`, use:

```sh
export PATH="$(go env GOPATH)/bin:$PATH"
```

Copy the placeholder environment file manually:

```sh
cp .env.example .env
```

Provide one Telegram bot token, one numeric allowed Telegram user ID, and one Monobank token. Defaults:

```dotenv
DATABASE_PATH=./data/monobot.db
SYNC_INTERVAL=8h
LOG_LEVEL=info
HTTP_TIMEOUT=15s
```

`SYNC_INTERVAL` and `HTTP_TIMEOUT` use Go duration syntax. `SYNC_INTERVAL` must be at least one minute and must allow one minute per unique discovered account. `HTTP_TIMEOUT` bounds each Telegram and Monobank HTTP request. Telegram's server-side long-poll wait is capped at 10 seconds and, when possible, leaves one second for network overhead; unusually short timeouts use throttled zero-second polls instead. `Europe/Kyiv` is fixed in code and cannot be overridden through `TZ` or another environment setting. Configuration changes require a process restart. Never commit `.env` or put real values in docs, examples, issues, or logs.

The application reads the process environment rather than loading `.env` implicitly. For local development, `make run` sources the trusted local `.env` without printing it and starts the process. Normal mode makes Telegram `getMe`/`getUpdates` and Monobank discovery/statement requests through the configured official endpoints; do not run it with live credentials without approval. Stop it with Ctrl-C or SIGTERM.

## Routine verification

```sh
make fmt
make verify
```

`make verify` performs the formatting check, build, and lint. The equivalent direct commands are:

```sh
gofmt -w <changed-go-files>
go build ./...
golangci-lint run ./...
```

There is no automated test suite (ADR 0009). All commands are reproducible without credentials. Live Telegram and Monobank calls require explicit user approval.

Phase 3 was verified locally on 2026-11-29 using temporary `httptest` fake servers and an injected clock. The runs covered both supplied payloads, unknown and malformed JSON, empty statements, method/path/authentication, path escaping, inclusive-second conversion, 401/403/429/500/503 responses, delta-seconds and HTTP-date `Retry-After`, retry bounds, cancellation, per-attempt timeout, and shared limiter spacing across endpoints and retries. The rate/retry scenarios passed 100 consecutive runs without real delays. Follow-up runs verified timeout-then-retry recovery, redirect rejection without a second request or cross-origin `X-Token` forwarding, and bounded handling of overflowing `Retry-After` values. The temporary harnesses were removed afterward; no live Monobank or Telegram traffic was made.

Phase 4 was verified locally on 2026-11-30 using temporary call-counting `httptest` servers, injected clocks, and temporary file-backed SQLite databases. The runs covered exact initial API boundaries and field mapping, personal/managed discovery deduplication, successful and failed restart recovery, recent-run coalescing, persisted anchors, disjoint gaps, large-range splitting, empty-response coverage, no covered-range refetching, older-backfill anchor immutability, overlapping on-demand requests, progress/delay estimates, empty discovery, malformed and out-of-window responses, non-success status, timeout, cancellation, and scheduler wait/non-overlap plus in-flight cancellation. A temporary SQLite trigger rejected coverage insertion after statement insertion and confirmed rollback of both rows and coverage. The complete harness passed normally and with the race detector, followed by repeated runs. Temporary harnesses, databases, and binaries were removed afterward; no live Monobank or Telegram traffic was made.

Phase 5 was verified locally on 2026-11-30 using a temporary Go harness and temporary file-backed SQLite databases. The runs covered known and unknown MCCs, positive, negative, and zero `amount` values, supplementary `operationAmount`, category aggregation, identical labels under distinct MCCs, holds, matching personal and managed IBANs, non-matching and uncertain transfers, multiple accounts and currencies, inclusive/exclusive statement boundaries, empty periods, month boundaries, and both 2026 Kyiv DST transitions. Full-row snapshots confirmed raw statement immutability. Reports remained partial when committed account ranges were missing despite statement timestamps, became complete only after coverage commits, and exposed no account IDs or IBANs. The harness passed normally and with the race detector. A follow-up race-enabled label harness verified rejection of malformed/full masked values, retention of the supplied masked-PAN shape, and consistent non-sensitive disambiguation of duplicate account labels. Temporary harnesses and databases were removed afterward; no fake or live network server was needed and no Monobank or Telegram traffic was made.

Phase 6 transport was verified locally on 2026-11-30 using temporary `httptest` Telegram servers. The runs covered `getMe`, exact `getUpdates` method/parameters, message and callback subscription, cancellation of blocked initialization and polling requests, clean `Run` return, redirect refusal, and static errors that omit token-bearing URLs and response text. The complete harness passed normally, with the race detector, and for 25 additional consecutive runs. Temporary harnesses and binaries were removed afterward; no live Telegram or Monobank traffic was made.

Phase 6 authorization was verified locally on 2026-11-30 using a temporary `httptest` Telegram server and sequential message/callback updates through the real polling and middleware path. Authorized private messages and callbacks reached handlers with the root context. Wrong or missing senders, groups, mismatched private chats, sender-chat messages, inline or missing-message callbacks, callbacks attached to another sender's message, and mixed updates were ignored without handler execution or a Telegram response. Non-positive configured IDs failed before `getMe`; final polling cancellation remained clean. The harness passed normally and with the race detector, followed by 25 additional race-enabled runs. Temporary harnesses and binaries were removed afterward; no live Telegram or Monobank traffic was made. Command behavior remains unimplemented and unverified.

## Git hooks

The tracked development hooks are `.githooks/pre-commit` and `.githooks/commit-msg`.

The pre-commit hook exports the staged index into a private temporary directory, then checks formatting, lints, and builds all packages there. Unstaged fixes cannot make a broken staged commit pass, and unrelated unstaged files do not affect the checks.

The commit-msg hook runs the locally installed commitlint against `commitlint.config.js` (conventional commits). Install its exact dependencies once per clone:

```sh
npm ci
```

A missing commitlint installation fails the hook loudly; it never skips validation silently. `node_modules/` is Git-ignored and is not needed on the VPS.

Enabling it changes Git configuration and therefore requires explicit user approval:

```sh
git config core.hooksPath .githooks
```

Do not initialize a repository or enable this path merely as part of code generation. The hook intentionally fails when `go.mod` or required tools are missing rather than silently skipping checks. Ensure Go's binary installation directory is on `PATH` before invoking Git with the hook enabled.

## MCC reference

`internal/categories/mcc.json` is the single canonical supplied Ukrainian catalog, loaded by `internal/categories` with `go:embed`. Phase 0 validated all 981 entries as UTF-8 JSON with four-digit string keys, including `0742` and `7997`. Phase 5 moved that catalog without creating a second source. Preserve zero-padded keys and valid UTF-8 JSON.

## Debugging safely

- Prefer structured debug logs with account identifiers redacted.
- Do not dump `.env`, HTTP authorization headers, full API responses, or the production database into a session.
- For cache issues, inspect covered ranges as well as statement rows; an empty range can be valid complete coverage.
- For report discrepancies, distinguish raw rows from report-only exclusions.
- For deployment failures, keep the running binary untouched until build and migration checks succeed.
