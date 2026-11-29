# ADR 0009: No automated test suite

- Status: accepted
- Date: 2026-11-29

## Context

The user decided to remove all Go test files and every requirement for automated tests from the project plans. Earlier phases were verified by the now-deleted suite; this ADR records the change so that historical verification claims are not mistaken for a current safety net.

## Decision

No `_test.go` files are kept and no tests are required for new behavior. `Makefile`, `.githooks/pre-commit`, and `deploy/post-receive` no longer invoke `go test`. Verification consists of `gofmt`, `go build ./...`, `golangci-lint run ./...`, local runs against fake servers and temporary SQLite databases, and review against the documented invariants. Live Monobank/Telegram calls still require explicit user approval. Test-related requirements in earlier ADRs (including ADR 0005's hook test steps) and in skill workflows are withdrawn.
