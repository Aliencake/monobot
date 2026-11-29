# ADR 0007: GORM AutoMigrate and a compact three-table schema

- Status: accepted; supersedes ADR 0002
- Date: 2026-11-29

## Context

The initial plan selected repository-owned versioned SQL migrations and a statement cache containing complete raw JSON. During schema review, the user chose GORM `AutoMigrate`, asked for simpler tables, and explicitly rejected `raw_json` to reduce SQLite storage. The application remains single-user with one process and does not need generic migration infrastructure.

## Decision

Use GORM `AutoMigrate` at normal startup and in `-migrate-only` mode. Do not maintain a separate SQL migration runner or `schema_migrations` table. SQLite still uses foreign keys, WAL, a busy timeout, and one application writer; read-only queries may use additional WAL connections.

The schema has three tables:

1. `accounts` stores only safe-label metadata, known IBANs, `recent_anchor`, and per-account operational sync state.
2. `statement_items` stores every field from the supplied statement example, keyed by `(account_id, statement_id)`, with nullable optional fields. Unrecognized API fields are intentionally ignored and no `raw_json` copy is stored.
3. `statement_ranges` stores normalized half-open coverage. Its `(account_id, from_unix)` key identifies one normalized range start.

Statement rows remain immutable under report rules and duplicate response IDs do not replace previously cached facts. A complete response window and its range coverage commit in one GORM transaction. Empty successful responses still create coverage.

## Consequences

GORM models are the only schema definition, and tests exercise real temporary SQLite databases and repeated `AutoMigrate`. The statement cache is smaller, but newly introduced Monobank response fields are unavailable until explicitly modeled. `AutoMigrate` does not replace a deliberate future strategy for data transformations or destructive schema changes. Deployment still backs up SQLite before `-migrate-only`, stops the application writer, and treats schema-initialization failure as requiring compatibility inspection or restoration rather than blindly restarting old code.
