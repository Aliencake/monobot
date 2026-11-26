# Balance and transaction statistics

## Report scope

The first release provides:

- `/balance` — current Monobank accounts and balances.
- `/stats` — expenses, income, transaction counts, MCC categories, and account sections for preset or custom periods.
- `/sync` — explicit history synchronization and backfill.
- `/status` — coverage and synchronization status.

All user-facing prose is Ukrainian. Telegram command names remain Latin.

## Current balances

Balances come from live `client-info`, not statement calculations. Display:

1. Personal accounts.
2. Jars.
3. Managed-client accounts, when present.

Keep currencies in separate sections/subtotals. Show `balance` and `creditLimit` independently; do not call their sum "available" without confirming the bank's semantics. Jars and managed accounts must not be silently folded into personal-account totals.

## Custom periods

Users select a preset or enter dates in the syntax documented by `/help`. Interpret calendar dates in `Europe/Kyiv`:

```text
[start of first Kyiv day, start of day after last Kyiv day)
```

A one-day report therefore covers the full local day, including 23- or 25-hour DST days. Store and compare Unix seconds, but never construct local days by blindly adding 24 hours. Convert half-open internal boundaries to API-inclusive seconds only in the Monobank client.

## Raw statement interpretation

- `amount` is the signed account-currency value used for account totals.
- Negative amounts contribute to gross expenses; positive amounts contribute to gross income.
- Zero amounts remain visible in transaction details but do not change totals.
- `operationAmount` is supplementary transaction detail, not a second value to add.
- `currencyCode` is mandatory in aggregate keys. Different currencies are never summed or converted.
- Expenses and income are gross values. Cashback and other credits are not netted against category expenses in the initial release.
- Statement balance snapshots are not added together and are not a substitute for live balances.

## Exclusions and own transfers

Raw cached rows never change when a report rule changes.

Exclude from finalized expense/income totals:

1. Rows with `hold: true`.
2. Transfers detectable as between the user's own accounts.

Own-transfer detection initially uses `counterIban` matched against known IBANs from personal and managed `client-info` accounts. Apply the same deterministic rule to both sides where present. Do not treat a broad financial MCC or a name similarity alone as proof of ownership.

If ownership cannot be established, leave the row visible and report the classification limitation rather than silently dropping it. Later manual category/transfer overrides must be stored separately from raw statement data.

Excluded holds and transfers may appear in a separate informational count so the user can reconcile report totals against raw statements.

## MCC categories

The supplied `mcc.json` uses string keys and Ukrainian names. Convert the numeric API value to exactly four digits before lookup:

```text
742  → 0742 → Ветеринари
7997 → 7997 → (catalog value)
```

Do not parse the catalog keys into integers. Unknown codes produce a visible fallback such as `Інше (MCC 9999)` and never cause a transaction to disappear. Multiple MCCs may share a category label; aggregation by label is acceptable only if documented in the report model.

Use `originalMcc` for audit/detail display when useful; the initial category mapping uses `mcc` consistently.

## Suggested Ukrainian report structure

```text
Витрати та надходження
Період: 01.11.2026 — 26.11.2026 (Europe/Kyiv)
Рахунок: <user-safe label>

UAH
  Витрати:  …
  Надходження: …
  Операцій: …

Категорії (UAH)
  <category>  <expense>  <count>
  …

Виключено: <hold count> очікуваних, <transfer count> власних переказів
Покриття кешу: <complete/partial status>
```

Do not expose full account IDs, IBANs, tokens, or masked values beyond what the user explicitly chooses to display. Use safe account labels based on type, currency, and existing masked PAN information.

## Slow or incomplete synchronization

Before fetching multiple missing windows, estimate the number of API calls and minimum delay from the shared limiter. Acknowledge the command immediately and provide progress without flooding Telegram. Cancellation or failure must leave existing committed coverage usable.

A partial report must be visibly marked as partial; never present it as a complete period. A fully cached period requires no Monobank statement request.

## Required tests

- Kyiv single-day, month-end, leap-day, and DST periods.
- Positive, negative, and zero amounts in minor units.
- Two currencies in one account set remain separate.
- Holds and known own transfers excluded without raw-row mutation.
- Unknown `counterIban` and absent IBAN are not falsely excluded.
- MCC zero-padding and unknown-code fallback.
- Empty periods and all-excluded periods.
- Gross cashback/income behavior.
- Stable category ordering and correct Ukrainian/Telegram text escaping.
