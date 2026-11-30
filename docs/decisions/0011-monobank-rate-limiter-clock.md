# ADR 0011: Use x/time/rate with explicit-time reservations

- Status: accepted
- Date: 2026-11-29

## Context

All Monobank routes share one request-per-minute budget, including retries. The limiter must have no burst and must be verifiable without waiting 60 real seconds. `rate.Limiter.WaitN` uses the process wall clock internally, so calling it directly would prevent deterministic fake-server verification with an injected clock.

## Decision

Use `golang.org/x/time/rate v0.16.0` with limit `rate.Every(time.Minute)` and burst one. Each client owns one limiter shared by client-info calls, statement calls, and retries. The Monobank `Clock` interface supplies both `Now` and cancellable `Sleep`; the limiter calls `ReserveN(clock.Now(), 1)` and `DelayFrom(clock.Now())` instead of `WaitN`. A canceled reservation is returned to the limiter. Positive waits include a one-nanosecond rounding guard because the dependency converts through floating-point seconds and truncates durations; requests must never start earlier than the required interval.

## Consequences

The client and limiter share an injectable clock, allowing local verification of spacing, backoff, and `Retry-After` without real delays or live network access. Every retry must pass through the limiter again. The project adds the small `x/time` module dependency; no custom token-bucket implementation is needed.
