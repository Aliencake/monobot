---
name: Statement cache and synchronization
description: Use when changing SQLite statement storage, covered ranges, startup/backfill sync, the eight-hour scheduler, or duplicate-fetch prevention.
---

Read `../../../docs/monobank.md` and `references/cache-invariants.md`. Treat coverage correctness as more important than synchronization speed. No automated tests (ADR 0009); verify with local fake servers and temporary SQLite databases.

## Workflow

1. Write down the requested range, existing covered ranges, missing gaps, and API-sized chunks before coding.
2. Keep every invariant in `references/cache-invariants.md`; never derive completeness from transaction timestamps or `MAX(range_end)`.
3. Commit each complete response window and its coverage atomically; failures advance nothing.
4. Serialize work per account and coalesce overlapping callers rather than duplicating requests.
5. Schedule the next run only after the previous run finishes; cancellation stops timers and in-flight work.
6. Verify locally with a call-counting fake server per the Phase 4 gate in `../../../BUILD.md`.

A report may use committed older windows after a later window fails, but it must visibly remain partial. Never silently drop a gap or treat a transaction timestamp as proof of coverage.
