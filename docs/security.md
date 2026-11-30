# Security and privacy

## Single-user boundary

This bot is private even though it uses a shared Telegram transport. `MONOBANK_TOKEN` authenticates only to Monobank; it does not authorize Telegram users.

Every message, callback, inline action if later added, and group update must be rejected unless all applicable checks pass:

- the Telegram sender ID equals `TELEGRAM_ALLOWED_USER_ID`;
- the chat is the intended private chat;
- callback sender and associated message ownership are validated;
- the handler is not reached before authorization.

Fail closed for malformed or missing identity data. Do not reveal balances, sync status, account metadata, or detailed errors to rejected users.

The global telebot middleware requires the sender ID and private-chat ID to equal `TELEGRAM_ALLOWED_USER_ID`. Messages sent on behalf of a chat are rejected. A callback must come from that sender, refer to a non-inline message sent by this bot, and retain the same private chat; mixed message/callback updates and missing identity fields are rejected. Rejected updates are ignored without a Telegram response, and no registered handler runs.

## Secrets

The local `.env` contains exactly one Monobank token plus the Telegram credentials and configuration. Only `.env.example` is committed.

Production secrets live in `/etc/monobot/monobot.env`, readable only by the deployment/service identities that require them. Do not:

- commit or upload `.env`;
- print environment files during debugging;
- include tokens in command-line arguments, URLs, errors, logs, screenshots, or issue reports;
- use real credentials anywhere in the repository;
- expose Monobank's `X-Token` or Telegram bot token to subagents.

Log redaction must cover authorization headers, Telegram token-bearing URLs, raw payload fragments, and full account identifiers.

## Financial data at rest

SQLite contains transaction descriptions, counterparties, balances, comments, account identifiers, and potentially IBANs. Protect it as sensitive personal financial data:

- store production state under `/var/lib/monobot` with restrictive ownership and mode;
- keep database, WAL, SHM, and backups outside Git and web-served paths;
- restrict backup access equally to the live database;
- include database and backup handling in retention/deletion decisions;
- use only the minimum account metadata needed for synchronization and own-transfer matching.

Raw API responses must not be logged merely for convenience. Example payloads in the repository use the supplied synthetic examples or sanitized fabricated values.

## Network exposure

Long polling requires outbound HTTPS only. Do not add a public HTTP server, Telegram webhook, debug listener, metrics listener, or pprof endpoint without a new reviewed requirement.

Use explicit HTTP timeouts and TLS through the standard Go HTTP client. Alternative base URLs must be validated locally; production defaults remain the official Monobank and Telegram HTTPS endpoints. Telegram redirects are not followed because bot tokens are embedded in request paths.

## Telegram output

- Use safe account labels rather than full identifiers.
- Escape dynamic text for the selected Telegram parse mode.
- Split long reports without leaking one user's data to another chat.
- Return generic user-facing errors while retaining redacted diagnostic context in service logs.
- Avoid unsolicited transaction notifications in the initial release.

## Deployment and hooks

Git hooks execute code and must be treated as trusted deployment code:

- review tracked hook changes before enabling or deploying them;
- restrict write access to the bare repository, temporary source directory, release directory, environment file, and systemd unit;
- keep the default hook/service identity model aligned with private `0700` database and backup access, or design explicit ACLs before using separate identities;
- grant only narrowly scoped permission to stop, start, and inspect the `monobot` service;
- never run builds as root;
- do not source an untrusted environment file;
- leave the running release untouched when build, configuration, or backup fail;
- after the service has been stopped for migration, leave it stopped on failure until schema compatibility or backup restoration has been verified.

The systemd unit runs an unprivileged user with filesystem protections. Any relaxation requires an ADR and review.

## Live testing

No agent may perform a live API or Telegram smoke test without explicit user approval. When approved, use the smallest necessary request, avoid dumping responses, and record only redacted verification results.
