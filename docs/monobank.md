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
- The maximum request window is the user-confirmed supplied constraint of one month plus a one-hour allowance. Phase 4 uses the conservative fixed interpretation of 31 days plus one hour: **2,682,000 seconds**. External verification was explicitly waived on 2026-11-26. Convert half-open internal ranges to inclusive API seconds with explicit boundary handling; the synchronizer passes `[from,to)` unchanged to the typed client, which alone emits `to-1`.
- Do not claim unbounded historical availability. Older on-demand ranges use the same gap and failure handling, and an API failure never advances coverage.

## Typed client

`internal/monobank.Client` implements both endpoints with typed responses. Base URL, HTTP client, token, clock, and limiter are injectable; the default base URL is `https://api.monobank.ua`. The client does not retain raw JSON. It ignores unrecognized fields, preserves nullable optional fields, rejects malformed or `null` success payloads, and bounds successful response bodies to 16 MiB.

Statement methods accept half-open Unix ranges `[from, to)` and emit `from` and `to - 1` in the URL. Account IDs occupy one escaped path segment. The client does not enforce a maximum window; Phase 4 owns gap splitting.

Every request is an authenticated `GET` with `X-Token`. Redirects are never followed, including for injected HTTP clients: a 3xx response is a non-retryable status error, so no extra request bypasses the limiter or forwards the token to another origin. Returned errors contain only static operation context and, where applicable, an HTTP status: they do not wrap transport/URL errors or include tokens, account IDs, or response bodies. The client itself does not log.

## Rate limiting, retries, and failures

- Each client owns one limiter shared by client-info, statements, and every retry. `golang.org/x/time/rate` uses burst one and explicit-time reservations with the injected clock; cancellable sleeps limit request start times to at least 60 seconds apart (ADR 0011).
- The caller's context covers limiter waits, backoff, and all attempts. `Options.RequestTimeout` is applied separately to each HTTP attempt after the limiter wait, so the normal one-minute spacing cannot consume the request timeout.
- Safe GET operations retry transport failures, per-attempt timeouts, and HTTP 408, 429, 500, 502, 503, and 504. Caller cancellation/deadlines, other statuses, malformed payloads, and oversized responses are not retried.
- The default policy is at most three attempts, exponential backoff starting at one second with jitter, and a maximum retry delay of one minute. Both attempt count and delay are bounded.
- Standard `Retry-After` delta-seconds and HTTP-date values are honored using the injected clock. A server delay above the maximum suppresses the retry rather than retrying early or waiting without a client-side bound. No undocumented rate-limit header names are used.
- A 429, exhausted timeout/retry policy, cancellation, malformed payload, or partial database write is not successful coverage.
- Redact `X-Token`, URL credentials, raw response bodies containing financial data, and account identifiers from normal logs.

## Range model

Internally every range is half-open: `[from, to)`. This makes adjacent ranges merge without overlap. Convert to the API's inclusive seconds only at the client boundary and handle the one-second edge cases explicitly.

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

1. Load configuration and migrate SQLite. Capture startup `now` once for the recent run, then discover accounts through `client-info`; the same `now` is used for every missing anchor and requested range in that run.
2. If an account has no sync state, set `recent_anchor` to the start of one user-confirmed maximum-size statement window ending at the captured `now`. Persist this anchor independently of statement rows and range endpoints before fetching statements.
3. Target `[recent_anchor, now)`. On the first sync this produces the single initial large request; if the account was offline longer than one API window, split the missing work into valid chunks.
4. Subtract **all** covered ranges from the target and fetch only the gaps. A later covered range must never hide an earlier disjoint gap.
5. After startup work finishes or fails safely, begin the scheduler loop.

Restarting immediately after a successful sync must not request the same covered range again. Downtime longer than one API window produces multiple missing chunks, not an oversized request.

## Recurring algorithm

`SYNC_INTERVAL` is a Go duration, default `8h`. It controls an internal scheduler rather than OS cron.

Each scheduled run rediscovers current accounts through `client-info`. For each currently discovered account, target `[recent_anchor, now)` and subtract all covered ranges again. Accounts retained only for older history are not synchronized after disappearing from discovery. When the recent range is fully covered, this leaves only the newly uncovered interval since the previous run; when an older disjoint gap exists, it remains visible and is retried. Never use `MAX(statement_ranges.to_unix)` as a completeness cursor and never use the latest transaction timestamp. An account with no transactions still advances empty coverage.

Older on-demand backfills have their own requested ranges and do not move `recent_anchor`; otherwise an old report could unintentionally make every recurring run traverse unrelated historical gaps.

The scheduler waits until a run completes before starting the interval timer. This prevents overlap if several accounts and rate limiting make a run long. A shutdown signal must cancel the current request and stop future runs.

## Older report periods

A custom `/stats` period may predate startup history. `internal/statements` exposes current gap planning, on-demand synchronization, per-window progress, and a minimum remaining delay based on the shared one-minute spacing. The estimate excludes limiter contention, retries, `Retry-After`, latency, and other endpoint calls. Telegram handlers use these values to acknowledge slow work and report committed progress rather than a guaranteed completion time. Fill only uncovered gaps on demand and split them into API-sized requests. Once coverage is committed, repeated or contained requests use SQLite only. Users can also request explicit backfill through `/sync` with a documented period syntax.
