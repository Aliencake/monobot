# Cache invariants and test matrix

## Invariants

- Raw statement data is immutable; report exclusions are derived separately.
- Coverage means a complete successful account/window response, including an empty array.
- Rows and coverage for one window commit atomically.
- `recent_anchor` is persisted on first sync; recurring sync subtracts all coverage from `[recent_anchor, now)` rather than trusting `MAX(range_end)`.
- Neither range coverage nor `recent_anchor` is the same as maximum statement `time`.
- Exact, contained, adjacent, and overlapping cached ranges require no new request for their covered portions.
- A failed later chunk cannot invalidate earlier committed chunks or claim its own range.
- One application process/writer; scheduler and manual `/sync` cannot duplicate per-account work.

## Minimum test matrix

| Scenario | Required assertion |
|---|---|
| Empty database startup | One conservative maximum-size initial window, persisted `recent_anchor`, and complete coverage |
| Immediate restart | No statement call for the covered range |
| Disjoint old gap plus newer range | Gap remains missing and is fetched despite a later range end |
| Empty statement response | Coverage advances despite zero rows |
| No transactions for months | Next sync subtracts all coverage from `[recent_anchor, now)`; old transaction time is never used |
| Two disjoint cached ranges | Only middle and outer gaps requested |
| Duplicate response rows | One row per account/statement ID |
| Insert/coverage failure | Transaction rollback; retry remains possible |
| Range larger than API limit | Sequential valid chunks, no oversized request |
| Manual and scheduled overlap | Coalesced/serialized without duplicate calls |
| Long run and shutdown | No overlapping run; context cancels timer/request |

Use a temporary file-backed SQLite database and a call-counting `httptest.Server`.
