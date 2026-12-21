---
source: beyond
kind: night
title: "Night of 2026-12-09"
generated: 2026-12-11T02:30:00Z
filters: "night=2026-12-09"
rows: 17
---

# Night of 2026-12-09

## Summary

| Metric | Value |
|---|---|
| clears | 5 |
| stuck | 0 |
| closed | 0 |

## Wins

| ID | Mission | Title | Repo | PR |
|---|---|---|---|---|
| 01a25fd3-1a00-7001-8001-000000000001 | daily-digest | Send the daily digest email | api | https://github.com/example/api/pull/42 |

## Needs you

| ID | Mission | Kind | Detail |
|---|---|---|---|
| 01a260e5-c280-7010-8010-000000000010 | mail-outbox | Bug report | Port 5432 refuses connections inside the sandbox. |
| 01a2608a-3500-7013-8013-000000000013 | nightly-sync | Stuck | The player crashed. |
| 01a25f77-8c80-7016-8016-000000000016 | deps-bump | Stuck | The mission used up its limit. |
| 01a25ec0-7180-7015-8015-000000000015 | old-cleanup | Stuck | The deadline passed. |

## Timeline

| Time | Mission | From | To | What happened |
|---|---|---|---|---|
| 2026-12-10T12:00:00Z | daily-digest | new | queued | queued from the mission file |
| 2026-12-10T12:05:00Z | daily-digest | queued | playing | a player slot opened |
| 2026-12-10T12:50:00Z | daily-digest | playing | waiting_ci | the player finished, PR #42 |
| 2026-12-10T13:00:00Z | daily-digest | waiting_ci | playing | CI red: test (ubuntu) |
| 2026-12-10T13:30:00Z | daily-digest | playing | checkpoint | CI green on 89abcde |
| 2026-12-10T13:40:00Z | daily-digest | checkpoint | won | every goal met |
| 2026-12-10T16:40:00Z | nightly-sync | checkpoint | failed | 1 goal unmet |
| 2026-12-10T17:00:00Z | mail-outbox | new | queued | queued from the mission file |
| 2026-12-10T17:20:00Z | mail-outbox | playing | stuck | the player stopped: bug reported |
