# API-001: Digest email never sends

| Field | Value |
|---|---|
| Found | 2026-12-01 |
| Domain | API |
| Severity | High |
| Status | Open |
| Repo | api |

## Where
lib/digest/mailer.ex:42

## What goes wrong
The digest job finishes but no mail reaches the outbox.

## How to check
Run the digest job and read the outbox table.
