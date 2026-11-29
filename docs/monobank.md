# Monobank integration and statement synchronization

The supplied `routes-example.md` is the repository's response-shape reference. The user confirmed the supplied API constraints on 2026-11-26 and explicitly waived external documentation verification. Do not use live traffic to discover behavior without user approval.

## Endpoints

### `GET /personal/client-info`

Used for current balances and account discovery. The response can contain:

- client identity and permissions;
- accounts with ID, balance, credit limit, type, currency, masked PAN, and IBAN;
- jars with balances and optional goals;
- managed clients and their accounts.

Balance and credit limit remain separate display values. Accounts, jars, and managed accounts are separate sections; do not infer a net or available balance formula without a documented requirement.

### `GET /personal/statement/{account}/{from}/{to}`

Used for immutable statement history. Cache every supplied field, including descriptions, MCC/original MCC, hold state, signed amount, operation amount, currency, commission, cashback, balance, comments, receipt/invoice IDs, and counterparty details. To keep SQLite storage compact, unrecognized response fields are intentionally ignored rather than preserved in `raw_json`.

The statement `id` is unique per account in this application, enforced by `(account_id, statement_id)`. Do not assume it is globally unique across accounts.

## Supplied and user-confirmed constraints

- The supplied reference states **one request per minute for all routes**. Implement one process-wide limiter, no burst, shared by balances and statements.
- Amounts are in minor units and stored as `int64`.
- Statement range parameters are Unix seconds interpreted using Kyiv-local request boundaries as required by the API.
- The maximum request window is the user-confirmed supplied constraint of one month plus a one-hour allowance. External verification was explicitly waived on 2026-11-26. Convert half-open internal ranges to inclusive API seconds with focused boundary tests.
- Do not claim unbounded historical availability. Older on-demand ranges use the same gap and failure handling, and an API failure never advances coverage.

## Rate limiting, retries, and failures

- Limit start times to at least 60 seconds apart across all endpoints.
- Use injectable clocks so tests do not sleep for a minute.
- Apply a context and explicit HTTP timeout to every request.
- Retry only operations known to be safe, with bounded exponential backoff and jitter.
- Honor verified rate-limit/retry headers and standard `Retry-After` behavior when present; do not assume undocumented header names.
- A 429, timeout, cancellation, malformed payload, or partial database write is not successful coverage.
- Redact `X-Token`, URL credentials, raw response bodies containing financial data, and account identifiers from normal logs.

## Range model

Internally every range is half-open: `[from, to)`. This makes adjacent ranges merge without overlap. Convert to the API's inclusive seconds only at the client boundary and test the one-second edge cases.

For each account, `statement_ranges` stores only completely successful coverage. A requested range is handled as follows:

```text
requested [A, D)
covered       [B, C)
missing   [A, B) + [C, D)
```

Multiple covered intervals can create multiple gaps. Subtract all of them, then split each gap into API-sized windows. Do not require an exact range match.

### Atomic completion

For every fetched window, one SQLite transaction must:

1. Insert or idempotently reconcile every modeled statement row.
2. Insert/merge the window's coverage.
3. Commit only after all rows and coverage succeed.

An empty successful array still records coverage. If any step fails, roll back both rows and coverage for that window. Earlier independently committed windows remain valid.

## Startup algorithm

1. Load configuration, migrate SQLite, and discover accounts through `client-info`.
2. If an account has no sync state, capture startup `now` and set `recent_anchor` to the start of one user-confirmed maximum-size statement window ending at `now`. Persist this anchor independently of statement rows and range endpoints.
3. Target `[recent_anchor, now)`. On the first sync this produces the single initial large request; if the account was offline longer than one API window, split the missing work into valid chunks.
4. Subtract **all** covered ranges from the target and fetch only the gaps. A later covered range must never hide an earlier disjoint gap.
5. After startup work finishes or fails safely, begin the scheduler loop.

Restarting immediately after a successful sync must not request the same covered range again. Downtime longer than one API window produces multiple missing chunks, not an oversized request.

## Recurring algorithm

`SYNC_INTERVAL` is a Go duration, default `8h`. It controls an internal scheduler rather than OS cron.

For each account, target `[recent_anchor, now)` and subtract all covered ranges again. When the recent range is fully covered, this leaves only the newly uncovered interval since the previous run; when an older disjoint gap exists, it remains visible and is retried. Never use `MAX(statement_ranges.to_unix)` as a completeness cursor and never use the latest transaction timestamp. An account with no transactions still advances empty coverage.

Older on-demand backfills have their own requested ranges and do not move `recent_anchor`; otherwise an old report could unintentionally make every recurring run traverse unrelated historical gaps.

The scheduler waits until a run completes before starting the interval timer. This prevents overlap if several accounts and rate limiting make a run long. A shutdown signal must cancel the current request and stop future runs.

## Older report periods

A custom `/stats` period may predate startup history. Fill its uncovered gaps on demand, split into API-sized requests, and acknowledge estimated delay. Once coverage is committed, repeated or contained requests use SQLite only. Users can also request explicit backfill through `/sync` with a documented period syntax.

## Required tests

- Exact, contained, disjoint, adjacent, and multi-gap range subtraction.
- Empty response coverage and restart behavior.
- Persisted initial anchor, exact first-run window, and disjoint gaps surviving a newer covered range.
- Latest transaction far older than the newest covered range.
- Partial insert failure does not mark coverage.
- Duplicate rows across overlapping responses remain unique.
- Large ranges and Kyiv DST boundaries split correctly.
- All endpoints share spacing, including retries.
- Scheduler non-overlap and cancellation.
- No real network calls in automated tests.
