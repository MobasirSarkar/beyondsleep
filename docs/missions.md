# Mission files

A mission is one Markdown file in the `missions/` folder of your base repo. It says what to reach and why. It never says how: the player decides the steps, the files and the number of pull requests.

## Example

```markdown
---
repo: api
by: "07:00"
max_budget_usd: 20
boss: [prod-tag]
---
# Daily usage digest for the team

## Why
The team asked for one morning email that shows how the app is used.
No digest job exists yet.

## Done when
- a digest reaches the team address at 00:00 local time for the previous day
- it shows a 7-day column and the change from the week before
- a broken section shows as unavailable; the rest still sends
- CI is green on the pull request

## Context
The mailer lives in lib/app/messaging. Jobs run on Oban.
```

## Starting a mission

Push the file to `main` of your base repo, in `missions/`. The Arena pulls the base repo, and on its next tick `beyond serve` queues every mission file on `origin/main` whose name it has never queued.

- Each name starts once. Editing a file after it started changes nothing; write a new mission instead.
- Only files at the top of `missions/` count. Keep drafts in a subfolder such as `missions/drafts/`; moving one up and pushing is the go.
- Untracked files and commits not yet on `origin/main` never start.
- A file that does not parse is logged once and skipped. Fix it and push again.
- `beyond start <file>` on the Arena still queues a file by hand.

## Front matter

YAML between `---` lines. Every field is optional except `repo`. A missing field takes the value from [config](config.md#defaults).

| Field | Type | Meaning |
|---|---|---|
| `repo` | string | Name of a repo in the config `repos` list |
| `base` | string | Branch to start from. Default: the repo's `base`. |
| `by` | time `"HH:MM"` or RFC 3339 | Deadline. The player is told it. After it passes, the engine stops the player and reports. |
| `max_budget_usd` | number | The total for every run of the mission: players, resumes and checkpoints. Each run gets what is left as `claude -p --max-budget-usd`. With less than $1 left, no new run starts and the mission goes stuck. Claude Code estimates spend and can pass it by one turn. Runs whose cost Claude did not report count as nothing. |
| `pace` | `use the time` or `finish fast` | Told to the player with the deadline |
| `lives` | integer | Retries after a failed checkpoint. Default 2. |
| `boss` | list of boss-level ids | Steps to queue after the win, in order. Each id must exist in a [pack](packs.md#boss-levels). Empty: the mission ends at the win and the pull request waits for you. |

The mission id is the file name without `.md`.

## Sections

| Section | Required | Use |
|---|---|---|
| `# <title>` | yes | One line. Shown on the board and in the recap. |
| `## Why` | yes | The reason. Players make better choices when they know it. |
| `## Done when` | yes | A bullet list. The checkpoint tests each line. Write lines a reviewer can check from the pull request, CI and the repo. |
| `## Context` | no | Facts the player cannot find in the repo: where things live, decisions already made, links. |

Other sections, such as `## Anti-patterns`, pass to the player and the checkpoint unchanged.

## Lifecycle

```mermaid
stateDiagram-v2
  [*] --> queued
  queued --> playing: a player slot is free
  playing --> waiting_ci: push
  waiting_ci --> playing: CI red, resume with the log
  waiting_ci --> checkpoint: CI green
  checkpoint --> playing: a line not met, one life used
  checkpoint --> waiting_ci: the head moved or CI is no longer green
  checkpoint --> failed: no lives left
  failed --> playing: beyond resume
  checkpoint --> won: every line met
  won --> boss: boss list not empty
  won --> [*]: boss list empty
  boss --> shipped: you approve each step
  boss --> playing: you reject, with your reason
  playing --> stuck: bug report or deadline passed
  stuck --> playing: beyond resume
  playing --> resting: the account hit its usage limit
  resting --> playing: an account has usage left
  shipped --> [*]
  closed --> [*]
```

| State | Meaning |
|---|---|
| `queued` | Waiting for a free player slot |
| `playing` | A Claude session is working |
| `waiting_ci` | The session ended its turn; the engine waits for CI. No tokens are used. |
| `checkpoint` | A separate read-only session tests each done-when line against the pull request. It gets the whole mission file. Each tick checks that the head it judges is still the pull request's and still green; if not, the check stops and the mission waits for CI again, without using a life. |
| `won` | Every line met and CI green |
| `boss` | A boss-level step waits for you |
| `shipped` | Every boss-level step approved and run |
| `failed` | The checkpoint failed with no lives left. The recap lists the unmet lines. |
| `stuck` | A bug report, a crash, a spent budget, no pull request, or the deadline passed. The recap says why. |
| `resting` | The player's Claude account hit its usage limit. The mission resumes its session on its own, on another account with usage left or when the limit lifts. It uses no life. |
| `closed` | You ended it with `beyond done` and no pull request. Any state but `closed` can close. |

## Resuming a stuck mission

Fix what stopped the player, then run this on the Arena:

```sh
beyond resume <mission> "<what you fixed>"
```

The same Claude session continues in the same worktree, with your note. A resume costs no life: lives count only the checkpoint's retries. It also wakes a `resting` mission before its account's limit lifts.

A mission whose deadline has passed needs a new one: `beyond resume --by 18:00 <mission> "<note>"`. `--by` takes `HH:MM`, the next such time, or an RFC 3339 time.

A failed mission resumes with the unmet lines and your note. It has no lives left, so its next unmet checkpoint fails it again. `--lives 2` gives it two more retries; the number must be more than now.

A mission stuck on its budget needs more: `beyond resume --budget 60 <mission> "<note>"` sets a new total, which must be more than the current one. The flag goes before the mission name.

## Ending a mission by hand

When a mission's work lands without Beyond, for example you finished it yourself and merged its pull request, mark it won:

```sh
beyond done --pr 470 phoenix-tests-1-design "finished by hand and merged"
```

Beyond checks on GitHub that the pull request is merged and comes from the mission's branch, `beyond/<mission>`. Then it stops any running player or checkpoint and sets the mission to `won` with that pull request. Lives, budget and the deadline do not matter. This also closes a `failed` or `stuck` mission whose pull request you merged anyway. A mission already `won` cannot be marked done again.

When the work needs no pull request, or you drop it, leave out `--pr`:

```sh
beyond done phoenix-tests-1-design "folded into another mission"
```

The mission becomes `closed`, from any state. Beyond stops its player or checkpoint and keeps its branch.

## Cleanup

Every 10 minutes `serve` removes the worktrees of missions that ended for good:

| Mission | Worktree | Local branch |
|---|---|---|
| `won`, pull request merged | Removed, even with changes left in it | Deleted |
| `won`, pull request still open | Kept for your review | Kept |
| `closed` | Removed when clean; kept if it has uncommitted changes | Kept |
| `failed`, `stuck`, `resting` | Kept to resume | Kept |

The pull request and the remote branch stay on GitHub. A removed worktree leaves Orca's sidebar on Orca's next scan. A player tab closes once its mission stops playing.

Never resume a player's Claude session by hand. Beyond cannot see that session, so the board keeps saying stuck. `beyond resume` refuses while any process other than a shell works in the mission worktree, and names it.

## What the player receives

The engine builds the prompt from the file: the title, the why, the done-when list, the context, the deadline and the pace. It adds one rule: never end a turn while background work runs, because Beyond reads the end of a turn as the end of the work. Other rules come from [packs](packs.md).
