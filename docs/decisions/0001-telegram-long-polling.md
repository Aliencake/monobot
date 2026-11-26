# ADR 0001: Telegram long polling only

- Status: accepted
- Date: 2026-11-26

## Context

The bot serves one user from a Debian VPS. Webhooks would require public HTTPS, ingress configuration, webhook-secret validation, and an HTTP framework.

## Decision

Use telebot v3 long polling as the only Telegram transport. Do not include Gin/Echo or a public HTTP listener in the initial application.

## Consequences

Deployment needs outbound HTTPS but no inbound firewall rule. Transport and handlers remain separate so a future webhook would require a new reviewed ADR rather than implicit framework residue. Graceful shutdown must cancel polling.
