# Packs

A pack holds your rules, setup and boss levels. It is a normal [Claude Code plugin](https://code.claude.com/docs/en/plugins-reference.md) with one extra folder, `beyond/`. Beyond Sleep invents no rule format of its own.

Keep packs in your own repos. Your team's rules, skills and names stay out of the engine.

## Layout

```
team-pack/
  .claude-plugin/plugin.json   plugin manifest
  skills/                      Claude Code skills
  agents/                      subagents
  hooks/hooks.json             hooks
  commands/                    slash commands
  beyond/
    guidance.md                always-on guidance for players
    bosses.yaml                boss levels
```

Every folder is optional. A pack with only `beyond/bosses.yaml` is valid.

## How the engine loads packs

For each player run:

| Pack part | How it reaches the player |
|---|---|
| Plugin parts (skills, agents, hooks, commands, MCP servers) | `claude -p --plugin-dir <pack>` |
| `beyond/guidance.md` | Joined across packs, passed with `--append-system-prompt-file` |
| `beyond/bosses.yaml` | Each `deny` pattern becomes a deny rule in a per-run `--settings` file |

Players never run with `--bare`: it turns hooks off, including pack hooks.

Players run unattended with `--permission-mode bypassPermissions`: nothing waits for a person at night. Hooks still run in that mode, so a pack's `PreToolUse` hook that answers `deny` is the hard limit. Put every step a player must never take there.

## Guidance

`guidance.md` replaces what a `CLAUDE.md` does today. Plugins cannot carry a `CLAUDE.md`.

Write each rule as when and why, not as a ritual:

```markdown
- Run the migration check before you push a migration: CI rejects a migration without a down step.
```

Keep it short. Long, always-loaded rule lists cost tokens on every turn and make agents slower and more careful, not more correct.

## Boss levels

A boss level is a step that cannot be undone. Players can ask for it; only you can clear it.

```yaml
- id: prod-tag
  title: Ship a production release
  run: [gh, api, --method, POST, "repos/{repo}/git/refs", -f, "ref=refs/tags/{tag}", -f, "sha={sha}"]
  params:
    tag: release-tag
    sha: commit-sha
  deny:
    - "Bash(git push * v*)"
    - "Bash(gh release create *)"
  rollback: Tag the previous release again.
```

| Field | Required | Meaning |
|---|---|---|
| `id` | yes | Used in mission `boss` lists and in `beyond boss` |
| `title` | yes | Shown on the board and in the recap |
| `run` | yes | The command, as a list of arguments. Never a shell string. |
| `params` | no | Placeholders the player fills, each with a kind from the table below |
| `deny` | no | [Claude Code permission rules](https://code.claude.com/docs/en/permissions.md) denied to every player |
| `rollback` | yes | How to undo the effect, or "none" if it cannot be undone |

The command is fixed by your pack, not by the player. A player only supplies parameter values, and each value must parse as its kind. `{repo}` is filled by the engine from the mission.

| Kind | Accepts |
|---|---|
| `commit-sha` | 40 lowercase hex characters |
| `release-tag` | `v` and a semantic version: `v1.4.2` |
| `pr-number` | a positive pull request number |
| `branch` | a git branch name that does not start with `-` and has no `..` |

A placeholder fills one argument and never splits into several. No value can add an argument, a flag or a shell word.

## The flow

```mermaid
sequenceDiagram
  participant Player
  participant Engine as Beyond Sleep
  participant You
  Player->>Player: tries a denied command
  Note over Player: Claude Code denies it and shows the reason
  Player->>Engine: beyond boss prod-tag --param tag=v1.4.2 --param sha=<sha> --why "<text>"
  Engine->>Engine: parse each value as its kind, queue the request
  Engine->>You: listed in the daily recap
  You->>Engine: beyond approve <request>
  Engine->>Engine: show the final arguments, run them under your login
```

1. The player hits a denied command. Claude Code shows the deny reason, and the player ends its work with a request. It never waits for an answer.
2. The engine parses every parameter as its kind and rejects the request if one fails.
3. The recap lists the request. Nothing asks you at night.
4. `beyond approve <request>` runs on your base machine, under your own login, in a clean checkout of the mission repo. It prints the exact argument list first and runs it without a shell. `beyond reject <request> <reason>` resumes the player with your reason.

## Deny rules are not the hard limit

Deny patterns stop honest mistakes. The hard limit is credentials: the identity the arena uses must not be able to do the step at all. For example, give the arena its own GitHub identity, and let only your identity get deploy credentials from your cloud provider.

## Traps

| Trap | Effect | What the engine does |
|---|---|---|
| `--bare` | Turns off all hooks | Never used for players |
| Folder trust | Project `allow` rules wait until the folder is trusted; `deny` rules apply at once | Carries rules in packs and per-run settings, not in project files |
| `--max-budget-usd` | A client-side estimate; spend can pass it | Treated as a backstop, not as the plan |
