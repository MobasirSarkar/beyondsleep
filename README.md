# Beyond Sleep

Agents work through your goals while you sleep. You review the pull requests in the morning.

Beyond Sleep is a small Go engine that runs [Claude Code](https://code.claude.com) sessions on goals you write down, overnight and without you. One session works each goal from start to pull request. The engine waits for CI and resumes the same session when CI is red. In the morning you review pull requests with green CI. It never merges or releases: those steps stay yours.

## Set it up with your AI agent

Open Claude Code, or another coding agent, on the machine that will run the work, and paste this:

```text
Set up Beyond Sleep for me. Read and follow
https://raw.githubusercontent.com/MobasirSarkar/beyondsleep/main/GUIDE.md
```

The agent installs it, creates your private base repo, checks everything and prepares a first mission. You answer four questions, sign in to GitHub and Claude, and say yes before anything runs. You do not touch the code.

You need a Linux machine that stays on, a Claude account, and a GitHub repo with CI on pull requests. To do it by hand, follow the same [guide](GUIDE.md).

> **Status: young, and in daily use by its author.** Missions run with Claude Code's permission prompts off. Read [what protects you](#what-protects-you) first.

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
  You->>Engine: beyond recap
  Engine-->>You: what won, what is stuck and why
  You->>CI: review and merge
```

## What it does, and does not do

| Does | Does not |
|---|---|
| Starts one Claude session per mission, with the goal, the reason and the deadline | Split work into slices or tasks for the agent |
| Waits for CI and resumes the same session with the result | Start a fresh session for every fix |
| Calls a mission won when CI is green on its pull request | Review every step or every tool call |
| Resumes a session that hit its usage limit once the limit lifts | Ask you anything at night |
| Collects bug reports when a session's setup is broken | Choose models, tools or helpers for the agent |
| Prints a recap of the last day | Merge, release or hold production credentials |

## Words

The board, the commands and the docs use simple game words. Agents never see them: prompts use plain words (goal, done when, deadline, approval). You can change the words in the recap; see [docs/config.md](docs/config.md#theme).

| Word | Meaning |
|---|---|
| Base | Your laptop: missions, knowledge, setup. The source of truth. |
| Arena | The development machine where sessions run |
| Mission | One goal with a reason and a done-when list |
| Player | One Claude session and the helpers it chooses |
| Win | A pull request with green CI |
| Daily recap | What `beyond recap` prints: the last 24 hours |
| Bug report | A player reporting a problem with its setup, not with the product |

## Configurable by design

The engine fixes how work flows. You bring the rules, setup and words.

| Layer | What it holds | Format |
|---|---|---|
| Mission | Goal, why, done when, deadline, budget, what it waits for | [docs/missions.md](docs/missions.md) |
| Config | Repos, players at once, night window, recap, defaults, theme | [docs/config.md](docs/config.md) |
| Packs | Rules, hooks, skills, agents, guidance | A Claude Code plugin; [docs/packs.md](docs/packs.md) |

Fixed on purpose: agents read plain words only; green CI wins, and the done-when list guides the player but is not scored; sessions resume, they do not restart.

How the engine is built, and the rules every change follows: [docs/engineering.md](docs/engineering.md).

## What you fill in

`beyond init` writes your base repo from [`template/`](template). The workflow is ready in it; the rules and the knowledge are yours.

| In your base repo | What goes there |
|---|---|
| `beyond.yaml` | Your repos, budget and hours |
| `missions/drafts/` | Your goals. A draft never starts. One moved to `missions/` and pushed to `main` starts once the arena [pulls it](docs/missions.md#starting-a-mission). |
| `knowledge/` | What your code does not say. A note reaches an agent when it opens a matching file, runs a matching command or is asked about it. |
| `packs/starter/beyond/guidance.md` | Rules every player follows |
| `packs/starter/hooks/guard.json` | Commands no player may run |
| `packs/starter/skills/` | Your skills. `plan-missions` splits a task into drafts. |

You can use the same pack in your own sessions: `claude --plugin-dir packs/starter`.

## What protects you

Players run with permission prompts off, because nobody is there to answer them. Three things limit them:

| Limit | Stops |
|---|---|
| The guard, on from the start | Pushes to `main` and the default branch, merges, tags, releases and skipped git hooks. It stops mistakes, [not an agent that hides a command](docs/packs.md#the-guard-is-not-the-hard-limit). |
| Your GitHub settings | Everything, if you require a pull request for `main` and give the machine a login that cannot merge. `beyond doctor` warns when `main` is open. |
| Budget and deadline | A mission that runs on. Each has both. |

Players can read and write whatever the machine's user can. Use a machine or VM without production credentials.

## Commands

| Command | Who | Does |
|---|---|---|
| `beyond init --repo <owner/name> <folder>` | You | Writes a new base repo from the template |
| `beyond doctor` | You, on the arena | Checks the machine, the logins, the base repo and each GitHub repo, and says how to fix what is wrong. It changes nothing. |
| `beyond serve` | Arena | Runs the engine: players and CI watch |
| `beyond start <mission.md>` | You, on the arena | Queues a mission by hand. A mission pushed to `missions/` on the base repo's `main` queues itself. |
| `beyond status` | You, on the arena | Lists recent missions and their state |
| `beyond recap` | You, on the arena | Prints the recap of the last 24 hours |
| `beyond resume [--budget <usd>] [--by <time>] <mission> <what was fixed>` | You, on the arena | Resumes a stuck or resting mission in its same session; `--budget` raises the total, `--by` sets a new deadline |
| `beyond done [--pr <n>] <mission> <why>` | You, on the arena | Ends a mission and stops its player: with `--pr`, won by a pull request you merged; without it, closed |
| `beyond events` | You, on the arena | Prints each mission change, push and merge as it happens |
| `beyond board` | You, on your laptop | Shows players, waits and history in the browser |
| `beyond bug <problem>` | Player | Reports a broken setup |

## Requirements

| Machine | Needs |
|---|---|
| Arena | Linux, `claude` (Claude Code), `gh` and `git`, and `python3` for the template's hooks. Players run in their own user and PID namespace, see [engineering](docs/engineering.md#players). |
| Laptop | Linux or a Mac, and `ssh` to the arena |
| Code | A GitHub repository with CI on pull requests |
| To install | Go 1.27.5. With Go 1.21 or later, this command downloads it for you: `GOTOOLCHAIN=auto go install github.com/MobasirSarkar/beyondsleep/cmd/beyond@main` |

One Linux machine can be both. On a Mac, `beyond serve` refuses to start, because macOS has no such namespace: run it on a Linux machine or VM. The Mac build is compiled in CI and not yet tested on a real Mac.

## Roadmap

| Next | Done when |
|---|---|
| An example repo and ready-made downloads | A new user ships a first mission alone |
| Boss levels: steps you approve in the morning, run by the engine | A player's release attempt is denied, queued and approved |
| The recap sent to you at a set time | It arrives without a command |

## License

[MIT](LICENSE)
