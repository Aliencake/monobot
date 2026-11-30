# monobot

A private, single-user Telegram bot for Monobank balances and transaction statistics. The application is being implemented with Go, telebot v3 long polling, GORM, and SQLite. Long polling means outbound connections only; no public HTTP server.

**Current status:** Phases 0–5 are implemented, and Phase 6 has its Telegram transport and authorization middleware. The typed Monobank client supports client-info and statements with injected dependencies, a shared one-request-per-minute limiter, explicit timeouts, bounded retries, and safe typed decoding. Normal mode initializes SQLite through GORM `AutoMigrate`, validates the bot with Telegram `getMe`, and runs cancellable long polling alongside account discovery, missing-range synchronization, and the non-overlapping scheduler; `-migrate-only` performs schema initialization without network activity. The internal statistics builder parses Kyiv calendar periods and produces currency-separated cached reports with MCC categories, report-only exclusions, safe account labels, and explicit cache coverage. Telegram command handlers and live balance formatting remain unimplemented. Logging uses standard-library `log/slog` with secret redaction. There is no automated test suite (ADR 0009).

## Core behavior

- Monobank balance and statistics reports.
- Custom-period statement statistics read from an immutable SQLite cache.
- Only missing statement ranges are downloaded, subject to a shared one-request-per-minute Monobank limiter.
- Startup synchronization plus a configurable internal scheduler (`SYNC_INTERVAL=8h` by default).
- One Telegram user authorized by numeric user ID.
- Push-to-deploy Git hook and systemd service templates for a Debian VPS hosting.

## Architecture

```text
Telegram
   │ long polling
   ▼
internal/telegram ───────► internal/stats ───────► internal/storage (SQLite)
   │                            ▲                         ▲
   │ balances                   │ cached statements       │ rows + covered ranges
   ▼                            │                         │
internal/monobank ◄──── internal/statements ◄─────────────┘
   ▲                            ▲
   └──── shared 1 req/min ──────┘
                                │
                     startup + internal scheduler
```

- `internal/telegram` authorizes the single user, parses commands, and formats reports; no accounting or synchronization algorithms.
- `internal/monobank` owns typed requests, authentication, timeouts, retries, and the shared limiter.
- `internal/statements` computes uncovered gaps, splits API-sized windows, commits responses with range coverage, and schedules recurring synchronization.
- `internal/storage` owns GORM `AutoMigrate`, immutable statement rows, covered ranges, and account/sync metadata.
- `internal/stats` reads cached rows and applies report-only classification: holds, own transfers, MCC categories, periods, accounts, currencies.
- `internal/categories` embeds the supplied MCC catalog and performs four-digit lookup.
- `cmd/monobot` wires configuration and dependencies, handles signals, and supports normal run and `-migrate-only` modes.

Concurrency: one process and one SQLite writer, one process-wide Monobank limiter with no burst, per-account sync serialization, and context cancellation through polling, scheduling, HTTP requests, and database work.

## Development

```sh
make tools       # install the pinned linter with go install
make fmt         # format Go source
make verify      # formatting check, build, lint
npm ci           # install commitlint for the optional commit-msg hook
```

Builds and lint require no credentials; there is no test suite. To start the configured process, copy `.env.example` to `.env`, fill in local values, and run `make run`. Normal mode performs Telegram polling plus Monobank discovery and statement requests; do not run it with live credentials without approval. See `docs/development.md` for toolchain pins and safe local setup.

## Documentation

- [`BUILD.md`](BUILD.md) — implementation sequence and definition of done.
- [`docs/development.md`](docs/development.md) — local setup and verification.
- [`docs/monobank.md`](docs/monobank.md) — API and synchronization invariants.
- [`docs/statistics.md`](docs/statistics.md) — accounting and formatting rules.
- [`docs/security.md`](docs/security.md) — secrets, authorization, and financial data.
- [`docs/deployment.md`](docs/deployment.md) — Git hooks, Debian, backups, and systemd.
- [`docs/decisions/`](docs/decisions/) — accepted architectural decisions.

## Agent workflow

The repository includes OpenCode skills under `.opencode/skills/` (including `ultracave` for terse conversation style), a read-only reviewer agent, and `/build-app` and `/review` commands. Project-wide engineering rules live in [`AGENTS.md`](AGENTS.md).
