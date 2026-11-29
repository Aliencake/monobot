---
name: Telegram bot handlers
description: Use when implementing telebot v3 long polling, single-user authorization, bot commands, callbacks, Ukrainian messages, or slow synchronization feedback.
---

Read `../../../README.md` (Architecture section) and `../../../docs/security.md`. The initial application has no public HTTP server.

## Workflow

1. Authorize the sender before any financial handler work. Require the configured numeric user ID and intended private chat; validate callback senders as well.
2. Keep Telegram handlers thin: parse input, call statement/stats/balance services, and format results.
3. Use telebot v3 long polling and propagate shutdown context into polling and in-flight handlers.
4. Keep slash commands Latin (`/start`, `/help`, `/balance`, `/stats`, `/sync`, `/status`) and all descriptions/messages Ukrainian.
5. Acknowledge potentially slow stats/sync immediately. Report estimated request delay and progress without flooding updates.
6. Coalesce duplicate sync commands through the statement service rather than creating independent API runs.
7. Split long reports by Telegram limits and escape dynamic account, merchant, comment, and error text for the chosen parse mode.
8. Return generic user-safe errors and redacted structured logs. Never send tokens, full account IDs, or raw API payloads.
9. Verify locally per the Phase 6 gate in `../../../BUILD.md`: authorized/unauthorized users, groups, forged/mismatched callbacks, invalid dates, cancellation, empty data, API failures, and long output.

Do not run the real bot or contact Telegram during automated development without explicit user approval.
