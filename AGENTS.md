# Project instructions

`monobot` is a single-user Ukrainian Telegram bot built with Go and telebot v3. It displays current Monobank balances and transaction statistics for custom periods. Telegram uses long polling only; there is no public HTTP server.

The current repository contains documentation and agent configuration. Follow `BUILD.md` for application implementation order and acceptance gates. Update that file when the agreed design changes.

## Authoritative references

- `BUILD.md` — implementation sequence and definition of done.
- `routes-example.md` — supplied Monobank response shapes and endpoint notes.
- `mcc.json` — zero-padded MCC string to Ukrainian category mapping.
- `docs/monobank.md` — API and synchronization invariants.
- `docs/statistics.md` — accounting and report rules.
- `docs/deployment.md` — Debian, Git hooks, and systemd deployment.

## Verification

Run these before considering a code change complete:

```sh
gofmt -w <changed-go-files>
go test -race ./...
go build ./...
golangci-lint run ./...
```

Add tests for new behavior. Tests must not require real Telegram or Monobank credentials and must not make live network calls. Use `httptest`, fixtures, fake clocks, and temporary SQLite databases.

Do not run `git commit`, `git push`, `git reset`, `git rebase`, enable Git hooks, or mutate Git configuration without explicit user approval.

## Intended layout

- `cmd/monobot` — process wiring, flags, Logrus setup, and the secret-redaction hook only.
- `internal/config` — environment parsing and validation.
- `internal/monobank` — typed API client and shared rate limiter.
- `internal/storage` — SQLite/GORM models, `AutoMigrate` schema initialization, and repositories.
- `internal/statements` — coverage tracking, gap synchronization, and scheduler.
- `internal/categories` — embedded MCC catalog.
- `internal/stats` — aggregation, transfer classification, and report models.
- `internal/telegram` — long polling, authorization, handlers, and Ukrainian formatting.

Keep transport, API, storage, and statistics logic separately testable. Do not put business logic in `main.go` or Telegram handlers.

## Security and privacy

- Never print, log, commit, or send `TELEGRAM_BOT_TOKEN`, `MONOBANK_TOKEN`, `.env` contents, full account identifiers, or unnecessary financial data.
- Only `TELEGRAM_ALLOWED_USER_ID` may use financial commands. Reject all other users, groups, and callbacks before handler work.
- `.env` is local-only; commit only `.env.example` with placeholders.
- The SQLite database contains sensitive financial data. Keep it outside Git and restrict filesystem permissions.
- Do not make live Monobank or Telegram calls without explicit user approval.

## Money, time, and API rules

- Store monetary values as signed `int64` minor units. Never use floating point for money.
- Treat `currencyCode` as part of every aggregate. Never add values in different currencies.
- Store timestamps as Unix seconds; interpret user-entered report dates in `Europe/Kyiv`.
- Use half-open internal ranges `[from, to)`. Handle Kyiv daylight-saving transitions and inclusive API seconds explicitly.
- All Monobank endpoints share one process-wide limiter: at most one request per 60 seconds, no burst.
- Every outbound request takes a context and has an explicit timeout. Retry only safe operations with bounded backoff.
- The statement window limit is the user-confirmed supplied constraint of one month plus a one-hour allowance. External verification was explicitly waived on 2026-11-26; test inclusive API-second conversion when implementing splitting.

## Statement cache invariants

- Statement items are immutable raw bank data, uniquely keyed by `(account_id, statement_id)`.
- Cache every modeled field from each returned statement item. Unrecognized fields are intentionally ignored; do not add a raw JSON copy unless the user requests it.
- Track successfully covered ranges separately from transaction timestamps.
- Empty successful responses advance coverage; failed or partial responses do not.
- Fetch only uncovered gaps, splitting them into API-sized windows.
- Commit a complete response window and its coverage atomically.
- Overlapping responses must be idempotent.
- On the first account sync, persist a `recent_anchor` at the start of the initial recent-history window.
- Startup and scheduled sync target `[recent_anchor, now)` and subtract all covered ranges, so disjoint gaps are retried and a maximum range timestamp is never mistaken for complete coverage.
- Scheduled sync never resumes from the latest transaction time.
- Default `SYNC_INTERVAL=8h`; scheduling occurs after the previous run finishes so runs cannot overlap.
- Statistics read from SQLite after synchronization. Raw cached rows are never modified to apply report exclusions.

## Statistics rules

- Exclude `hold` items and own transfers detectable through known account/IBAN ownership.
- Do not silently exclude uncertain transfers; surface classification limitations.
- Expenses and income are separate gross totals; cashback is not netted against expenses unless the user later requests it.
- Accounts, jars, and managed accounts are distinct balance sections.
- MCC values are formatted as four digits before lookup. Unknown MCCs have a visible Ukrainian fallback.
- Bot messages and reports are Ukrainian; Telegram slash commands remain Latin.

## Documentation maintenance

Record significant changes in `docs/decisions/`. Keep `BUILD.md`, affected docs, and relevant skills synchronized with code changes. Do not claim that a feature, test, or deployment step is complete until it has actually been verified.
