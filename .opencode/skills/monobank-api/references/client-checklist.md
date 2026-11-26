# Monobank client checklist

## Types

- `client-info`: client, accounts, jars, and managed clients; preserve balance/creditLimit/currency distinctions.
- `statement`: account-scoped ID, Unix time, descriptions, `mcc`, `originalMcc`, hold, amount, operationAmount, currencyCode, commissionRate, cashbackAmount, balance, comments, receipt/invoice, counterparty fields, and raw JSON.
- Money uses `int64`; optional strings/numbers must distinguish absent from zero when behavior depends on it.

## HTTP behavior

- One client-owned limiter shared across every endpoint, no burst.
- Context deadline on each attempt and overall operation policy defined by the caller.
- Bound response body size and JSON decoding errors.
- Do not include raw financial response bodies in normal errors.
- Retry only verified-safe operations and cap total attempts/delay.
- Respect documented retry headers only after verification.

## Tests

Use table-driven tests for success fixtures, empty statement arrays, malformed JSON, 401/403/429/500, timeout, cancellation, and retry exhaustion. Assert no second attempt occurs when policy disallows it. Test path escaping and inclusive-second conversion. Never sleep for 60 real seconds.
