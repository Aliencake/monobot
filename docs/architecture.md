# Architecture

## Purpose

`monobot` serves one Telegram user. It obtains live balances and immutable statement history from Monobank, caches statement history in SQLite, and produces Ukrainian statistics for custom periods. Long polling means the VPS makes outbound connections only; no public HTTP ingress is required.

## Components

```text
Telegram
   │ long polling
   ▼
internal/telegram ───────► internal/stats ───────► internal/storage (SQLite)
   │                            ▲                         ▲
   │ balances                   │ cached statements       │ rows + covered ranges
   ▼                            │                         │
internal/monobank ◄──── internal/statements ◄─────────────┘
   ▲                            ▲
   └──── shared 1 req/min ──────┘
                                │
                     startup + internal scheduler
```

- **`internal/telegram`** authorizes the single Telegram user, parses commands, acknowledges slow work, and formats reports. It contains no accounting or synchronization algorithms.
- **`internal/monobank`** owns typed requests/responses, authentication, timeouts, retries, and the limiter shared by every Monobank call.
- **`internal/statements`** computes uncovered gaps, splits API-sized windows, commits responses with range coverage, and schedules recurring synchronization.
- **`internal/storage`** owns GORM `AutoMigrate` schema initialization, typed statement rows, covered ranges, and cached account ownership/sync metadata.
- **`internal/stats`** reads cached rows and applies report-only classification: holds, own transfers, MCC categories, periods, accounts, and currencies.
- **`internal/categories`** embeds the supplied MCC catalog and performs four-digit lookup.
- **`cmd/monobot`** wires configuration and dependencies, handles signals, and supports normal run and `-migrate-only` modes.

## Main flows

### Current balances

1. Telegram `/balance` is authorized.
2. The Monobank client fetches `client-info` through the shared limiter.
3. Accounts, jars, and managed accounts are formatted as separate sections.
4. Ownership metadata may be refreshed transactionally for transfer classification; balances are not served from statement history.

### Startup and recurring sync

1. Startup discovers accounts and calculates each account's missing recent range.
2. Missing ranges are split into user-confirmed API-sized windows and fetched sequentially.
3. Each complete response and its covered range commit atomically.
4. The scheduler waits `SYNC_INTERVAL` after the run completes, then subtracts all covered ranges from `[recent_anchor, now)` for each account. The anchor is persisted on first sync, and disjoint gaps are not hidden by a later range.
5. No second run starts while the previous run is active.

### Custom statistics

1. `/stats` parses the requested period in `Europe/Kyiv` into a half-open range.
2. Statement sync fills only uncovered gaps; the bot reports progress when rate limiting makes the wait visible.
3. Statistics query SQLite, never Telegram or Monobank row-by-row.
4. Report classification excludes holds and detectable own transfers without mutating raw data.
5. Results are grouped by account and currency and formatted in Ukrainian.

## Data ownership

- **Statement rows:** typed, immutable bank facts keyed by `(account_id, statement_id)`. Every supplied statement field is modeled; unrecognized fields are deliberately not persisted.
- **Covered ranges:** evidence that an account interval was successfully fetched, including empty intervals.
- **Account and sync metadata:** known account IDs, safe-label fields, IBANs, a per-account `recent_anchor`, and operational status. Recurring work subtracts all coverage rather than trusting a maximum range end; account metadata is not a source of stale balance responses.
- **Report models:** transient aggregates derived from raw rows; no user-specific accounting rule changes raw data.

## Concurrency model

- One process and one SQLite writer.
- One process-wide Monobank limiter with no burst.
- Per-account sync serialization and coalescing of overlapping requests.
- Context cancellation propagates through polling, scheduling, HTTP requests, and database work.
- Telegram handlers must not block long polling without acknowledgement and cancellation support.

## Operational boundaries

The application needs outbound HTTPS, a writable SQLite state directory, and a readable secret environment file. It needs no inbound firewall rule. Deployment and backups must use online-safe SQLite operations; copying a live database file directly is not a valid backup strategy.
