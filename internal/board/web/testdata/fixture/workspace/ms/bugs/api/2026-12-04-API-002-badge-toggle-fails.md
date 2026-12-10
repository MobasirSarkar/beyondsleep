# API-002: Badge rule toggle always fails

| Field | Value |
|---|---|
| Found | 2026-12-04 |
| Domain | API |
| Severity | Medium |
| Status | Fixed (PR [#88](https://github.com/example/api/pull/88)) |
| Repo | api |
| Verified | 2026-12-06 |

## Where
lib/badges/rules.ex:17

## Fix idea
Compare the rule id, not the struct.
