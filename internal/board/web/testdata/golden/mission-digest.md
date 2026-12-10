---
source: beyond
kind: mission
title: "Mission daily-digest: Send the daily digest email"
generated: 2026-12-11T02:30:00Z
filters: "id=01a25fd3-1a00-7001-8001-000000000001"
rows: 18
---

# Mission daily-digest: Send the daily digest email

## Mission

| Field | Value |
|---|---|
| id | 01a25fd3-1a00-7001-8001-000000000001 |
| slug | daily-digest |
| title | Send the daily digest email |
| repo | api |
| state | won |
| lives | 1 of 2 |
| deadline | 2026-12-11T07:00:00Z |
| pr_url | https://github.com/example/api/pull/42 |
| player | none |
| boss_levels |  |

## Goals

| Goal | Result | Evidence |
|---|---|---|
| the change is merged behind a flag | met | flag digest_v2 in config |
| CI is green | met | all checks passed |

## Timeline

| Time | From | To | What happened |
|---|---|---|---|
| 2026-12-10T12:00:00Z | new | queued | queued from the mission file · 2 lives left |
| 2026-12-10T12:05:00Z | queued | playing | a player slot opened · 2 lives left |
| 2026-12-10T12:50:00Z | playing | waiting_ci | the player finished, PR #42 · 2 lives left |
| 2026-12-10T13:00:00Z | waiting_ci | playing | CI red: test (ubuntu) · 1 life left |
| 2026-12-10T13:30:00Z | playing | checkpoint | CI green on 89abcde · 1 life left |
| 2026-12-10T13:40:00Z | checkpoint | won | every goal met · 1 life left |
