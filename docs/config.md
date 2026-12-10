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

## Where state lives

| What | Where |
|---|---|
| Missions and config | Your base repo, in git |
| Run state | `beyond.db` (SQLite) in `$XDG_STATE_HOME/beyond` on the arena |
| Code, pull requests, CI | GitHub |

Missions flow one way, from the base repo to the arena. Results come back through GitHub and the recap.
