# Config

One file, `beyond.yaml`, at the root of your base repo. The arena reads it after each `git pull`. Missions live next to it in `missions/`.

## Example

```yaml
timezone: Asia/Kolkata
players: 3

night:
  start: "23:00"
  recap: "08:30"

recap:
  file: recap.md
  command: [notify-send, Beyond Sleep]

defaults:
  by: "07:00"
  max_budget_usd: 20
  pace: use the time
  lives: 2

repos:
  - name: api
    github: your-org/api
    base: main
  - name: web
    github: your-org/web
    base: main

packs:
  - ./packs/team

theme: missions

orca:
  cli: /home/arena/.config/orca/cli/bin/orca-ide
  players: tab
```

## Fields

| Field | Default | Meaning |
|---|---|---|
| `timezone` | system zone | IANA zone for `night`, `by` and the recap |
| `players` | `2` | Players running at once on this arena |
| `night.start` | `"23:00"` | From this time, nothing asks you anything |
| `night.recap` | `"08:30"` | When the daily recap is written. Boss levels wait until then. |
| `recap.file` | `recap.md` | File name of the recap in the engine state folder. A name only, no folders. |
| `recap.command` | none | Optional argument list that receives the recap on stdin, to send it to chat or mail. Never a shell string. |
| `repos[].name` | required | Short name used by missions |
| `repos[].github` | required | `owner/repo` |
| `repos[].base` | repo default branch | Branch missions start from |
| `packs` | none | Pack folders inside the base repo. See [packs](packs.md). |
| `theme` | `missions` | Display words. See [theme](#theme). |
| `orca.cli` | none | Absolute path of the Orca CLI on the arena. When set, each running player shows live in Orca. See [watching players](#watching-players). |
| `notify` | none | Optional argument list run on each mission state change, with three more arguments: the mission, the new state (`queued`, `playing`, `waiting_ci`, `checkpoint`, `won`, `failed` or `stuck`) and a one-line note. It runs in the base repo folder, gets 10 seconds, and a failure is only logged. Never a shell string. |
| `orca.players` | `tab` | What a player's Orca tab shows: `tab`, Claude Code itself, or `log`, the headless player's run log. See [watching players](#watching-players). |

## Defaults

The `defaults` block sets mission fields that a mission file leaves out. See [missions](missions.md#front-matter).

| Field | Default |
|---|---|
| `defaults.by` | `"07:00"` |
| `defaults.max_budget_usd` | `20` |
| `defaults.pace` | `use the time` |
| `defaults.lives` | `2` |

## Precedence

Lowest to highest: engine defaults, `beyond.yaml`, the mission file.

Limits are the exception. Deny rules and boss levels only add up: a pack or a mission can add one, never remove one. This matches Claude Code, where a deny from any scope wins over an allow.

For a floor that no user can remove, put deny rules in Claude Code managed settings on the arena (`/etc/claude-code/managed-settings.json` on Linux). Only an administrator can write that file.

## Theme

The theme changes words on the board, in the recap and in command help. It never reaches a player.

Built-in themes:

| Key | `missions` | `plain` |
|---|---|---|
| base | Base | Home |
| arena | Arena | Sandbox |
| mission | Mission | Goal |
| player | Player | Agent |
| checkpoint | Checkpoint | Final check |
| lives | Lives | Retries |
| win | Win | Done |
| boss | Boss level | Approval |
| recap | Daily recap | Morning report |
| bug | Bug report | Setup problem |

A custom theme is a map with the same keys. Keys you leave out keep the `missions` word.

```yaml
theme:
  mission: Job
  player: Crew
  boss: Sign-off
```

## Watching players

With `orca.cli` set, `serve` shows every running player in [Orca](https://github.com/stablyai/orca) on the arena. It registers the repo clone in Orca once, with its non-Orca worktrees shown, so each mission worktree is an Orca workspace. Orca finds a worktree made by `git` only on its next scan, so before it opens a tab `serve` waits until Orca lists the worktree, asking every 2 seconds for up to a minute.

`orca.players` picks what the tab shows. Either way `serve` owns the player: sandbox, budget, stop and result work as without Orca, and the final check always runs headless with its log in a `Checkpoint: <slug>` tab, because it needs `--print`.

| | `log` | `tab` (default) |
|---|---|---|
| Claude runs | headless, `claude --print` under `serve` | interactive, in the tab, under `beyond player` |
| The tab shows | `beyond watch` on the run log: each tool call, the text and the end | Claude Code's own screen, with Orca's agent status and chat view |
| A turn ends when | Claude exits | Claude's Stop hook tells `serve`; Claude stays open in the tab |
| The budget stops it | `--max-budget-usd` | `serve`, when the cost Claude's status line reports reaches what the mission has left |
| CI red or a failed check | a new headless run resumes the session | `serve` types the resume prompt into the open tab |
| The tab closes | when the run ends | when the mission is won, failed or stuck, or `serve` stops |
| Orca cannot open the tab | the player runs; `serve` logs the `beyond watch <log>` command to run by hand | the player runs headless, as with `log` |

### Players in a log

1. `serve` tees the player's stream-json to `runs/<run id>.jsonl` in the state folder.
2. It opens a terminal tab, `Mission: <slug>`, that runs `beyond watch` on that log.
3. When the player ends, it closes the tab and deletes the log.

### Players in a tab

1. `serve` opens a `Mission: <slug>` tab that runs `beyond player --socket <socket> <run token>`.
2. `beyond player` asks `serve` for the Claude command, then starts Claude Code on the tab's terminal in the player's user and PID namespace. Claude stays in the tab's process group, so it can read the keyboard. It keeps the `ORCA_*` variables that Orca set in the tab, so Orca's hooks report its status; no other player gets them.
3. Claude's status line runs `beyond status-line` and its Stop hook runs `beyond turn-ended`. Both report to `serve` over the socket, which accepts them only from that player's namespace with its run token.
4. When the mission needs the player again, `serve` sends the resume prompt into the same Claude with `orca terminal send`, stripped of terminal control characters. A prompt over 16 KB goes into `.beyond-message.md` in the worktree, and the sent prompt tells the player to read it and delete it.
5. To stop the player at its budget, its deadline or the end of the mission, `serve` closes the tab. If Orca cannot close it, `serve` kills Claude.

If you close a player's tab by hand, `beyond player` stops Claude and tells `serve`. The run counts as stopped, not crashed: no life is spent, and on its next tick `serve` resumes the same session in a new tab. To stop a mission for good, use `beyond done`. If Claude quits by itself, the run counts as a crash, as it does headless.

### Claude accounts

With `orca.cli` set, every run uses a Claude account from Orca. `serve` reads `orca account list --agent claude` every 5 minutes: the account selected in Orca first, then Orca's other accounts, then the system login (`~/.claude`). Each run starts on the first account with usage left, with `CLAUDE_CONFIG_DIR` set to that account's home. Switch the account in Orca and the next run uses it.

When a run stops on its account's usage limit, `serve` reads the limit's reset time from the session transcript, records that the account rests until then, and sets the mission to `resting`. It uses no life. The mission resumes its session on the next account with usage left. In a tab, Claude waits at a limit without ending its turn, so `serve` reads the transcript every minute. While every account rests, no new mission starts, and a final check waits.

Without Orca, runs keep the login of `serve`'s own environment, and a resting mission waits for its own limit to lift.

### Mission rows

Each time a mission changes state, `serve` sets its worktree's row in Orca's sidebar with `orca worktree set`. The row is named `Mission: <slug>`. A mission that has no worktree yet has no row.

| State | Orca status | Row note | PR badge | Unread |
|---|---|---|---|---|
| `Queued` | `todo` | Queued, starts when a player slot is free | kept | |
| `Playing` | `in-progress` | Playing · spend so far | kept | |
| `WaitingCI` | `in-progress` | Waiting for CI | set | |
| `Checkpoint` | `in-review` | Final check · lives left | set | |
| `Won` | `in-review` | Won · PR green | set | yes |
| `Failed` | `in-review` | Failed · the unmet done-when lines | set | yes |
| `Stuck` | `todo` | Stuck · the reason | kept | yes |
| `Resting` | `in-progress` | Resting · the time the account's limit lifts | kept | |
| `Closed` | `in-review` | Closed by the owner | kept | |

`serve` only sets the unread mark; opening the row in Orca clears it. If Orca refuses a row, `serve` logs a warning and the mission goes on.

## Where state lives

| What | Where |
|---|---|
| Missions and config | Your base repo, in git |
| Run state | `beyond.db` (SQLite) in `$XDG_STATE_HOME/beyond` on the arena |
| Code, pull requests, CI | GitHub |

Missions flow one way, from the base repo to the arena. Results come back through GitHub and the recap.
