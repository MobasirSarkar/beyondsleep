---
repo: api
by: "07:00"
max_budget_usd: 5
---
# The health check reports the version that runs

## Why
After a deploy nobody can tell which version is live without opening the server.

## Done when
- `GET /health` returns the commit the build was made from, next to the status it returns today
- a test covers the new field
- the README's section on the health check names the new field
- CI is green on the pull request

## Context
Touch only the health check, its test and the README.
