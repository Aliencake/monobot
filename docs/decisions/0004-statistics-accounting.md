# ADR 0004: Report accounting and localization

- Status: accepted
- Date: 2026-11-26

## Context

The bot must report correct custom-period statistics without mixing currencies or double-counting pending and own-transfer entries. The supplied MCC catalog is Ukrainian and keyed by zero-padded strings.

## Decision

Use signed integer minor units, gross expenses/income, and mandatory currency/account grouping without conversion. Exclude holds and own transfers identifiable through known own IBANs. Apply exclusions at report time without changing raw rows; uncertain transfers are not silently excluded.

Interpret report dates in `Europe/Kyiv` using half-open ranges. Use four-digit MCC lookup with a visible Ukrainian fallback. Ukrainian is the interface language; slash commands remain Latin.

## Consequences

Statistics are reproducible from immutable raw data and can evolve without refetching. Users must be told when sync coverage is partial or transfer ownership is uncertain. No exchange-rate source is needed in the initial release.
