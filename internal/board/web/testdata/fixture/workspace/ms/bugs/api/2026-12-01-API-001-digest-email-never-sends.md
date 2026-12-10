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

## Affected
digest/{mailer_test,outbox_test,schedule_test,retry_test,unsubscribe_test,timezone_test,batch_size_test,template_render_test,bounce_test,locale_test,digest_window_test,digest_dedupe_test,digest_preview_test,digest_opt_out_test,digest_quiet_hours_test,digest_owner_only_test,digest_resend_test,digest_failed_mail_test}

| Run | Sent | Lost |
|---|--:|--:|
| 2026-11-30 | 0 | 412 |
