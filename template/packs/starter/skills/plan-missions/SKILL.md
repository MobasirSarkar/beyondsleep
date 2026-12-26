---
name: plan-missions
description: Split one task into Beyond Sleep mission drafts that can run in parallel, with an order where one needs another and one owner per file. Use when the user asks to plan, split or break a task into missions.
---

# Plan missions

Plan once, write drafts, and stop. Beyond Sleep starts them; you never do.

## 1. Read first

- The code the task touches. Name real files, functions and tests. Say "unverified" for what you could not read.
- `beyond.yaml` for the repo names, and `missions/` with `missions/drafts/`: a name that ran once never runs again.

## 2. Split by file ownership

- Two missions never edit the same file.
- A mission that needs another's code lists it in `after`. It starts once that one is won.
- Prefer a wide, shallow graph. A chain longer than 3 wants fewer, larger missions.
- One mission is one pull request that a reviewer reads in one sitting.
- Shared groundwork, such as a schema or a helper, is its own first mission.

## 3. Write each draft

Path: `missions/drafts/<plan>-<n>-<slug>.md`.

Front matter: `repo`, `by`, `max_budget_usd`, and `after: [<mission>]` where it waits.

- `# <title>`: the result in one line.
- `## Why`: the outcome, in the user's words.
- `## Done when`: lines a reader can check from the pull request, each naming a file, a function, a test or a number. Avoid "every", "all" and "nothing": list the things, or give a command and what it must print. End with "CI is green on the pull request".
- `## Context`: the files it owns ("Touch only: ..."), the exact test and lint commands, and the repo rules that matter here.

Green CI wins a mission and nothing scores the list, so put what matters most into a test.

## 4. Show the plan

Reply with the order as a diagram and a table: mission, repo, files it owns, waits for, budget. Then stop. A file moved to `missions/` and pushed starts work and spends money, so only the user does that.
