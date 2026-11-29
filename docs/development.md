# Development

## Current state

Phase 0 toolchain setup, the Phase 1 process skeleton, and Phase 2 SQLite persistence are implemented. The code validates environment configuration, emits redacted structured JSON logs through Logrus, handles SIGINT/SIGTERM, and exposes the intended internal package layout. Storage includes three GORM-managed tables, synchronized writes, WAL readers, account/sync metadata, immutable statement upserts, and atomic range coverage. Monobank, synchronization, statistics, and Telegram behavior are not implemented yet.

Normal mode opens the configured SQLite database, runs GORM `AutoMigrate`, and then waits for cancellation without making network calls. `-migrate-only` performs the same schema initialization and exits successfully only when migration succeeds.

## Pinned toolchain and selected dependencies

| Component | Version or policy |
| --- | --- |
| Go module language version | `1.26.10` (`go.mod`) |
| Development Go toolchain | `go1.26.10-X:nodwarf5`, `linux/arm64` |
| Debian VPS Go target | Go `1.26.10` or newer compatible release; install and verify the exact toolchain during Phase 7 |
| golangci-lint | `v2.15.0`, installed with `go install` into Go's default binary directory |
| Logging | `github.com/sirupsen/logrus v1.9.3` with JSON formatting and a security-specific redaction hook |
| Build commands | GNU Make `4.4.1` used in development; see `Makefile` |
| GORM | `gorm.io/gorm v1.31.2`; models and `AutoMigrate` schema initialization |
| GORM SQLite driver | `gorm.io/driver/sqlite v1.6.0`; CGO required |
| SQLite driver | `github.com/mattn/go-sqlite3 v1.14.22` through the GORM driver |

No VPS was accessed during Phase 0. The deployment documentation still requires reviewing and installing the recorded toolchain on the actual VPS with explicit approval.

The SQLite CLI is not installed in the current development environment. It is required for operational backup procedures later, not for storage tests; install it only with user approval.

## Prerequisites

- Git.
- Go `1.26.10` or newer, matching the `go.mod` language requirement.
- `make` for the repeatable commands.
- CGO build tools required by the GORM SQLite driver (`gcc`/`build-essential` on Debian).
- SQLite CLI for local inspection and operational backups in the database/deployment phases.
- No real credentials for unit/integration tests.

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

`SYNC_INTERVAL` and `HTTP_TIMEOUT` use Go duration syntax. `SYNC_INTERVAL` must be at least one minute and, after account discovery is implemented, must allow one minute per account. `Europe/Kyiv` is fixed in code and cannot be overridden through `TZ` or another environment setting. Configuration changes require a process restart. Never commit `.env` or put real values in tests, fixtures, docs, issues, or logs.

The application reads the process environment rather than loading `.env` implicitly. For local development, `make run` sources the trusted local `.env` without printing it and starts the process skeleton. Stop it with Ctrl-C or SIGTERM.

## Routine verification

```sh
make fmt
make verify
```

`make verify` performs the formatting check, race-enabled tests, build, and lint. The equivalent direct commands are:

```sh
gofmt -w <changed-go-files>
go test -race ./...
go build ./...
golangci-lint run ./...
```

All commands are reproducible without credentials. Live Telegram and Monobank calls require explicit user approval; automated tests use fakes only.

## Test organization

- Keep unit tests beside the package they exercise.
- Put API payload fixtures under the relevant package's `testdata/`.
- Use `httptest.Server` for Monobank and fake Telebot contexts/adapters for handlers.
- Inject clocks and rate limiters; tests must not wait one real minute per request.
- Use temporary SQLite files for repository and migration tests. In-memory SQLite can hide connection-specific behavior unless shared and constrained.
- Test restart behavior by reopening the same temporary database.
- Use call-counting fake API handlers to prove that cached ranges are not fetched again.
- Run the race detector for poller, scheduler, handler, and limiter changes.

## Git hooks

The tracked development hook is `.githooks/pre-commit`. It exports the staged index into a private temporary directory, then checks formatting, lints, tests with the race detector, and builds all packages there. Unstaged fixes cannot make a broken staged commit pass, and unrelated unstaged files do not affect the checks.

Enabling it changes Git configuration and therefore requires explicit user approval:

```sh
git config core.hooksPath .githooks
```

Do not initialize a repository or enable this path merely as part of code generation. The hook intentionally fails when `go.mod` or required tools are missing rather than silently skipping checks. Ensure Go's binary installation directory is on `PATH` before invoking Git with the hook enabled.

## MCC reference

`mcc.json` is the supplied Ukrainian catalog. Phase 0 validated all 981 entries as UTF-8 JSON with four-digit string keys, including `0742` and `7997`. During Phase 5, establish one canonical embedded copy under `internal/categories` as described in `BUILD.md`. Preserve zero-padded keys and valid UTF-8 JSON.

## Debugging safely

- Prefer structured debug logs with account identifiers redacted.
- Do not dump `.env`, HTTP authorization headers, full API responses, or the production database into a session.
- For cache issues, inspect covered ranges as well as statement rows; an empty range can be valid complete coverage.
- For report discrepancies, distinguish raw rows from report-only exclusions.
- For deployment failures, keep the running binary untouched until build and migration checks succeed.
