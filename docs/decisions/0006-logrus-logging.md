# 6. Use Logrus with a security-specific redaction hook

- Status: superseded by ADR 0008 on 2026-11-29
- Date: 2026-11-26

## Context

The process skeleton used a repository-owned `log/slog` handler for JSON output and redaction. The project prefers established, widely used dependencies over custom infrastructure where practical. Logrus provides the required logger, levels, structured fields, and JSON formatting, but it does not provide the credential redaction required by the security policy.

## Decision

Use `github.com/sirupsen/logrus` directly rather than maintaining `internal/logging` or another logging abstraction. `cmd/monobot` constructs an instance-based logger with `logrus.JSONFormatter` and installs a narrow Logrus hook that redacts configured secrets and sensitive fields. Configuration uses `logrus.Level` and continues to accept only `debug`, `info`, `warn`, and `error`.

## Consequences

Logging behavior and extension points now follow Logrus conventions. The redaction hook remains application-specific security code, not a general logging framework, and must be preserved when logger wiring changes.
