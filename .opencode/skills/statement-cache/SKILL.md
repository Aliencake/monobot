---
name: Statement cache and synchronization
description: Use when changing SQLite statement storage, covered ranges, startup/backfill sync, the eight-hour scheduler, or duplicate-fetch prevention.
---

Read `../../../docs/monobank.md` and `references/cache-invariants.md`. Treat coverage correctness as more important than synchronization speed.

## Workflow

1. Write down the requested range, existing covered ranges, missing gaps, and API-sized chunks before coding.
2. Use half-open `[from, to)` internally and `(account_id, statement_id)` uniqueness for raw rows.
3. Insert/reconcile every response row and mark the complete fetched window covered in one transaction.
4. Record empty successful responses as coverage. Roll back coverage for every partial/failed window.
5. Merge adjacent intervals only after success and preserve disjoint gaps.
6. Serialize work per account and coalesce overlapping callers rather than duplicating requests.
7. Persist `recent_anchor` on first sync. For startup/scheduled work, subtract all coverage from `[recent_anchor, now)` so disjoint gaps survive; never use latest transaction timestamps or `MAX(range_end)` as proof of complete coverage.
8. Schedule the next run after completion using `SYNC_INTERVAL`; cancellation must stop timers and in-flight work.
9. Add fake-server call-count tests and reopen a temporary DB to prove restart behavior.

A report may use committed older windows after a later window fails, but it must visibly remain partial. Never silently drop a gap or treat a transaction timestamp as proof of coverage.
