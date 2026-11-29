---
name: Monobank API
description: Use when adding or changing Monobank client-info/statement calls, authentication, rate limiting, retries, or API range handling.
---

Read `../../../routes-example.md` and `../../../docs/monobank.md` before changing API behavior. Follow `references/client-checklist.md` for implementation details.

## Workflow

1. Identify whether the work affects live balances, statement history, or the limiter shared by both.
2. Model the supplied JSON with explicit integer money/timestamps and safe nullable fields. Ignore unrecognized fields; no raw JSON copy (ADR 0007).
3. Keep base URL, HTTP client, token, clock, and limiter injectable. Production uses the official HTTPS endpoint.
4. Send `X-Token` without exposing it in URLs, errors, or logs.
5. Route every call and retry through the same no-burst 60-second limiter.
6. Use contexts, explicit timeouts, safe status decoding, and bounded retries for safe operations only.
7. Convert internal half-open ranges to API parameters only at the client boundary. Do not hardcode an unverified maximum statement window.
8. Verify against a local fake server per the Phase 3 gate in `../../../BUILD.md`.
9. Update `docs/monobank.md` when verified behavior changes.

Never make a live API request without explicit user approval. Never copy a real response, account identifier, or token into examples or logs.
