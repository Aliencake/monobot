---
name: Go testing and verification
description: Use when writing or debugging Go tests, API fixtures, SQLite integration tests, concurrency tests, fake clocks, or the required lint/test/build verification.
---

Read the verification rules in `../../../AGENTS.md` and the relevant acceptance phase in `../../../BUILD.md`.

## Workflow

1. Prefer table-driven tests around observable behavior and invariants rather than implementation details.
2. Use `httptest` for Monobank, sanitized `testdata` fixtures, telebot fakes/adapters, and temporary file-backed SQLite databases.
3. Inject clocks and limiters. Never sleep through production rate limits in tests.
4. Count fake API calls so a passing result cannot hide redundant fetches.
5. Reopen databases to test restart persistence and deliberately fail transactions to test coverage rollback.
6. Test cancellation, scheduler non-overlap, and concurrent Telegram/sync callers; run the race detector.
7. For report logic, cover money signs, zero values, unknown MCC, holds, own transfers, currencies, Kyiv DST, and empty sets.
8. Keep failures diagnostic: name the scenario and show expected ranges, calls, totals, or rows without real financial data.
9. Finish with `go test -race ./...`, `go build ./...`, `golangci-lint run ./...`, and a formatting check.

Do not weaken an assertion, remove a regression test, skip the race detector, or use live credentials merely to obtain a green run. If the agreed behavior is wrong, update the docs and test together with an explicit explanation.
