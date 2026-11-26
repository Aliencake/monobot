# ADR 0003: Cache statement coverage, not only transactions

- Status: accepted
- Date: 2026-11-26

## Context

Monobank routes are limited to one request per minute. The user requires immutable statement items and no refetching for already cached account/date ranges. Tracking only the newest transaction timestamp fails for empty periods and repeated overlapping requests.

## Decision

Cache raw statement items uniquely by `(account_id, statement_id)` and separately track successfully fetched half-open account ranges. Fetch only missing gaps, split into API-sized windows, and atomically commit each response with coverage. Empty successful responses count as coverage; failures do not.

The user confirmed on 2026-11-26 that the supplied maximum statement request window of one month plus a one-hour allowance is correct and explicitly waived external documentation verification. Use that supplied constraint when implementing window splitting, and test conversion from internal half-open ranges to inclusive API seconds.

On first sync, persist `recent_anchor` at the start of the initial recent window. Startup and an internal scheduler then subtract all covered ranges from `[recent_anchor, now)`, so later ranges cannot hide disjoint gaps. The scheduler runs every `SYNC_INTERVAL` (default `8h`), waiting after each completed run to prevent overlap. Older custom periods trigger separate gap-only backfill without moving the recent anchor.

## Consequences

Range subtraction, inclusive API conversion, and Kyiv boundaries require focused tests. Restarts and empty accounts do not cause redundant fetches. Synchronization can take minutes and Telegram handlers must acknowledge progress. A scheduled run is application-managed, not OS cron.
