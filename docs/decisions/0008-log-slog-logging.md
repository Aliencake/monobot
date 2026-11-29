# ADR 0008: Standard-library log/slog with a redacting handler

- Status: accepted; supersedes ADR 0006
- Date: 2026-11-29

## Context

ADR 0006 selected Logrus to avoid custom logging infrastructure. Logrus is in maintenance mode, and `log/slog` has provided structured, leveled JSON logging in the standard library since Go 1.21. The credential-redaction requirement exists under either choice, so the third-party dependency bought nothing that the standard library lacks.

## Decision

Use `log/slog` with `slog.NewJSONHandler`. `cmd/monobot` installs a small `slog.Handler` wrapper that redacts configured secret strings from messages and a `ReplaceAttr` callback that redacts sensitive attribute keys and secret-bearing values. `internal/config` exposes `slog.Level` and still accepts only `debug`, `info`, `warn`, and `error`. The `github.com/sirupsen/logrus` dependency is removed. Redaction of tokens, authorization headers, and financial identifiers remains mandatory and is verified by local runs.
