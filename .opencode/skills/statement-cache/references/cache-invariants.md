# Cache invariants

- Raw statement data is immutable; report exclusions are derived separately.
- Coverage means a complete successful account/window response, including an empty array.
- Rows and coverage for one window commit atomically.
- `recent_anchor` is persisted on first sync; recurring sync subtracts all coverage from `[recent_anchor, now)` rather than trusting `MAX(range_end)`.
- Neither range coverage nor `recent_anchor` is the same as maximum statement `time`.
- Exact, contained, adjacent, and overlapping cached ranges require no new request for their covered portions.
- A failed later chunk cannot invalidate earlier committed chunks or claim its own range.
- One application process/writer; scheduler and manual `/sync` cannot duplicate per-account work.

Verify the Phase 4 gate scenarios in `../../../BUILD.md` locally with a temporary file-backed SQLite database and a call-counting fake server.
