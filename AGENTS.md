# Project instructions

`monobot` is a single-user Ukrainian Telegram bot built with Go and telebot v3. It displays Monobank balances and custom-period transaction statistics. Telegram uses long polling only; there is no public HTTP server.

## Read before working

- `BUILD.md` — implementation phases, acceptance gates, and current progress. Update checkboxes only after verified work.
- `docs/monobank.md` — Monobank API, rate limits, statement cache and synchronization invariants.
- `docs/statistics.md` — accounting, exclusions, MCC categories, and report formatting.
- `docs/security.md` — secrets, authorization, and financial-data handling.
- `docs/development.md` — toolchain pins, local setup, and verification commands.
- `docs/deployment.md` — Debian, Git hooks, and systemd deployment.
- `routes-example.md` — supplied Monobank response shapes.
- `internal/categories/mcc.json` — canonical zero-padded MCC string to Ukrainian category mapping, embedded by `internal/categories`.
- `docs/decisions/` — accepted ADRs. Record significant changes in a new ADR and keep affected docs and skills synchronized.

## Layout

`cmd/monobot` is process wiring, flags, logging setup, and the secret-redaction handler only. Business logic lives in `internal/config`, `internal/monobank`, `internal/storage`, `internal/statements`, `internal/categories`, `internal/stats`, and `internal/telegram`. Keep transport, API, storage, and statistics logic separate; no business logic in `main.go` or Telegram handlers.

## Verification

Run before considering a code change complete:

```sh
gofmt -w <changed-go-files>
go build ./...
golangci-lint run ./...
```

The project has no automated test suite by user decision (ADR 0009); do not require or add tests. Verify behavior with local runs and review against the docs. Never make live network calls without explicit user approval.

## Hard rules

- Never print, log, commit, or send `TELEGRAM_BOT_TOKEN`, `MONOBANK_TOKEN`, `.env` contents, full account identifiers, or unnecessary financial data.
- Only `TELEGRAM_ALLOWED_USER_ID` may use financial commands. Reject all other users, groups, and callbacks before handler work.
- `.env` is local-only; commit only `.env.example` with placeholders. The SQLite database is sensitive: keep it outside Git with restrictive permissions.
- Money: signed `int64` minor units, never floating point, never mixed currencies. Timestamps: Unix seconds; user dates in `Europe/Kyiv`; ranges half-open `[from, to)`.
- All Monobank endpoints share one process-wide limiter: one request per 60 seconds, no burst. Every outbound request takes a context with an explicit timeout.
- Bot messages and reports are Ukrainian; Telegram slash commands remain Latin.
- After implementation and required verification succeed, commit the completed changes before finishing the task. Keep each commit scoped to the requested work. `git push`, `git reset`, `git rebase`, hook enabling, and Git configuration changes still require explicit user approval.
- Do not claim a feature or deployment step is complete until it has actually been verified.

## Conversation style

Use the `ultracave` skill (`.opencode/skills/ultracave`) in conversation: terse fragments, all technical substance kept, no fluff.
