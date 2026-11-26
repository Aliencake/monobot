---
name: Transaction reports and MCC categories
description: Use when implementing balances, custom-period statistics, Ukrainian report formatting, MCC mapping, holds, own transfers, or multi-currency aggregation.
---

Read `../../../docs/statistics.md`. Use `../../../mcc.json` as the supplied category reference until `BUILD.md` moves or copies it to its canonical embedded location.

## Workflow

1. Parse report calendar dates in `Europe/Kyiv` and construct half-open boundaries without assuming every day is 24 hours.
2. Ensure required statement gaps are synchronized before querying final statistics; visibly mark incomplete coverage.
3. Query raw cached rows, grouping by account and `currencyCode` using signed integer `amount` minor units.
4. Exclude holds and own transfers detected by known own-IBAN matches at report time. Never mutate raw rows or auto-exclude uncertain transfers.
5. Compute gross expenses and income separately. Do not net cashback against expenses or combine currencies.
6. Format MCC as `%04d`, look up the string key, and retain unknown entries with a Ukrainian fallback.
7. Format current balances from live `client-info`, with accounts, jars, and managed accounts separate and credit limits explicitly labeled.
8. Escape Telegram output, use safe account labels, and add golden tests for Ukrainian reports.

Test Kyiv DST/month boundaries, zero and signed values, unknown MCCs, absent/matching counterparty IBANs, all-excluded periods, empty results, and multiple currencies.
