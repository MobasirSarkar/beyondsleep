# Beyond Sleep

Agents work through your goals while you sleep. You only show up for the boss level.

Beyond Sleep is a small Go engine that runs [Claude Code](https://code.claude.com) sessions on goals you write down, overnight and without you. One session works each goal from start to pull request. The engine waits for CI, resumes the same session with the result, runs one check at the end, and sends you one recap in the morning. Steps that cannot be undone, such as a production release, wait for your approval.

> **Status: stage 0.** The formats below are fixed; the engine is not runnable yet. See [Roadmap](#roadmap).

## How a night goes

```mermaid
sequenceDiagram
  participant You
  participant Engine as Beyond Sleep
  participant Player as Claude session
  participant CI as GitHub CI
  You->>Engine: mission file (goal, why, done when)
  Engine->>Player: start with goal and deadline
  Player->>CI: push, open PR
  CI-->>Engine: red
  Engine->>Player: resume with the CI log
  Player->>CI: fix push
  CI-->>Engine: green: the mission is won
  Engine->>You: daily recap
  You->>Engine: approve boss level
```

## What it does, and does not do

| Does | Does not |
|---|---|
| Starts one Claude session per mission, with the goal, the reason and the deadline | Split work into slices or tasks for the agent |
| Waits for CI and resumes the same session with the result | Start a fresh session for every fix |
| Calls a mission won when CI is green on its pull request | Review every step or every tool call |
| Queues steps that cannot be undone and asks you in the morning | Ask you anything at night |
| Collects bug reports when a session's setup is broken | Choose models, tools or helpers for the agent |
| Writes one daily recap | Hold production credentials |

## Words

The board and the commands use simple game words. Agents never see them: prompts use plain words (goal, done when, deadline, approval). You can switch the theme; see [docs/config.md](docs/config.md#theme).

| Word | Meaning |
|---|---|
| Base | Your laptop: missions, knowledge, setup. The source of truth. |
| Arena | The development machine where sessions run |
| Mission | One goal with a reason and a done-when list |
| Player | One Claude session and the helpers it chooses |
| Win | A pull request with green CI |
| Boss level | A step that cannot be undone. Only you clear it. |
| Daily recap | The one message you read each morning |
| Bug report | A player reporting a problem with its setup, not with the product |

## Configurable by design

The engine fixes how work flows. You bring the rules, setup and words.

| Layer | What it holds | Format |
|---|---|---|
| Mission | Goal, why, done when, deadline, budget, boss levels to finish with | [docs/missions.md](docs/missions.md) |
| Config | Repos, players at once, night window, recap, defaults, theme | [docs/config.md](docs/config.md) |
| Packs | Rules, hooks, skills, agents, guidance, boss levels | A Claude Code plugin; [docs/packs.md](docs/packs.md) |

Fixed on purpose: agents read plain words only; green CI wins, and the done-when list guides the player but is not scored; a boss level is a deny rule plus a queue item and never asks at night; sessions resume, they do not restart.

How the engine is built, and the rules every change follows: [docs/engineering.md](docs/engineering.md).

## Commands

| Command | Who | Does |
|---|---|---|
| `beyond serve` | Arena | Runs the engine: players and CI watch |
| `beyond start <mission.md>` | You | Queues a mission by hand. A mission pushed to `missions/` on the base repo's `main` queues itself. |
| `beyond status` | You | Lists recent missions and their state |
| `beyond board` | You | Shows players, waits and boss levels |
| `beyond recap` | You | Prints the latest daily recap |
| `beyond approve <request>` | You | Runs an approved boss-level step under your own login |
| `beyond reject <request> <reason>` | You | Returns the request to the player with your reason |
| `beyond install --role base\|arena` | You | Sets up a machine |
| `beyond boss <id> --param <name>=<value> --why <text>` | Player | Requests a boss level |
| `beyond resume [--budget <usd>] [--by <time>] <mission> <what was fixed>` | You, on the arena | Resumes a stuck or resting mission in its same session; `--budget` raises the total, `--by` sets a new deadline |
| `beyond done [--pr <n>] <mission> <why>` | You, on the arena | Ends a mission and stops its player: with `--pr`, won by a pull request you merged; without it, closed |
| `beyond events [--after <event id>]` | You, on the arena | Prints each mission change, push and merge as it happens. See [events](docs/config.md#events). |
| `beyond pushed <repo> <branch> <commit>` | A git hook, on the arena | Reports a push to a repo GitHub does not have |
| `beyond bug <problem>` | Player | Reports a broken setup |

## Requirements

- Go 1.27 or later, built with `GOEXPERIMENT=jsonv2`
- `claude` (Claude Code), `gh` and `git` on the arena
- Linux on the arena (players run in their own user and PID namespace, see [engineering](docs/engineering.md#players))
- A GitHub repository with CI on pull requests

## Roadmap

| Stage | Scope | Done when |
|---|---|---|
| 0 | License, README, mission, config and pack formats | Formats are written down |
| 1 | One player end to end: start, CI wait, resume, bug report, recap | A real mission ends as a green PR with no human help |
| 2 | Packs, boss levels, `approve` and `reject` | A player's release attempt is denied and queued |
| 3 | Night trial on real work | No stops except boss levels |
| 4 | Mission board | "What needs me" is clear in five seconds |
| 5 | Themes, `install`, team setup guide, example pack | A new user ships a first mission alone |

## License

[MIT](LICENSE)
