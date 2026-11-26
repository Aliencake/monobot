# monobot

A private, single-user Telegram bot for Monobank balances and transaction statistics. The application is being implemented with Go, telebot v3 long polling, GORM, and SQLite.

**Current status:** Phase 0 and the Phase 1 configuration/process skeleton are implemented. Storage, API synchronization, reports, and Telegram handlers remain unimplemented. Normal mode currently waits for shutdown without network or database activity; `-migrate-only` fails closed until the schema is approved and migrations are implemented.

## Core behavior

- Monobank balance and statistics reports.
- Custom-period statement statistics read from an immutable SQLite cache.
- Only missing statement ranges are downloaded, subject to a shared one-request-per-minute Monobank limiter.
- Startup synchronization plus a configurable internal scheduler (`SYNC_INTERVAL=8h` by default).
- One Telegram user authorized by numeric user ID.
- Push-to-deploy Git hook and systemd service templates for a Debian VPS hosting.

## Development

```sh
make tools       # install the pinned linter with go install
make fmt         # format Go source
make verify      # formatting check, race tests, build, lint
```

Tests and builds require no credentials. To run the current process skeleton, copy `.env.example` to `.env`, fill in local values, and run `make run`. See `docs/development.md` for toolchain pins and safe local setup.

## Documentation

- [`BUILD.md`](BUILD.md) — implementation sequence and definition of done.
- [`docs/architecture.md`](docs/architecture.md) — components and data flow.
- [`docs/development.md`](docs/development.md) — local setup and verification.
- [`docs/monobank.md`](docs/monobank.md) — API and synchronization invariants.
- [`docs/statistics.md`](docs/statistics.md) — accounting and formatting rules.
- [`docs/security.md`](docs/security.md) — secrets, authorization, and financial data.
- [`docs/deployment.md`](docs/deployment.md) — Git hooks, Debian, backups, and systemd.
- [`docs/decisions/`](docs/decisions/) — accepted architectural decisions.

## Agent workflow

The repository includes OpenCode skills under `.opencode/skills/`, a read-only reviewer agent, and `/build-app`, `/test`, and `/review` commands. Project-wide engineering rules live in [`AGENTS.md`](AGENTS.md).
