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
  deny:
    - "Bash(git push * v*)"
    - "Bash(gh release create *)"
  show:
    - what will ship
    - the CI run on the release commit
  rollback: Tag the previous release again.
```

| Field | Required | Meaning |
|---|---|---|
| `id` | yes | Used in mission `boss` lists and in `beyond boss` |
| `title` | yes | Shown on the board and in the recap |
| `deny` | no | [Claude Code permission rules](https://code.claude.com/docs/en/permissions.md) denied to every player |
| `show` | no | What the player must attach to the request |
| `rollback` | yes | How to undo the effect, or "none" if it cannot be undone |

## The flow

```mermaid
sequenceDiagram
  participant Player
  participant Engine as Beyond Sleep
  participant You
  Player->>Player: tries a denied command
  Note over Player: Claude Code denies it and shows the reason
  Player->>Engine: beyond boss prod-tag --run "<exact command>" --why "<text>"
  Engine->>Engine: queue the request
  Engine->>You: listed in the daily recap
  You->>Engine: beyond approve <request>
  Engine->>Engine: run the exact command under your login
```

1. The player hits a denied command. Claude Code shows the deny reason, and the player ends its work with a request. It never waits for an answer.
2. The request holds the exact command, the reason and the items in `show`.
3. The recap lists the request. Nothing asks you at night.
4. `beyond approve <request>` runs on your base machine, under your own login, in a clean checkout of the mission repo. `beyond reject <request> <reason>` resumes the player with your reason.

## Deny rules are not the hard limit

Deny patterns stop honest mistakes. The hard limit is credentials: the identity the arena uses must not be able to do the step at all. For example, give the arena its own GitHub identity, and let only your identity get deploy credentials from your cloud provider.

## Traps

| Trap | Effect | What the engine does |
|---|---|---|
| `--bare` | Turns off all hooks | Never used for players |
| Folder trust | Project `allow` rules wait until the folder is trusted; `deny` rules apply at once | Carries rules in packs and per-run settings, not in project files |
| `--max-budget-usd` | A client-side estimate; spend can pass it | Treated as a backstop, not as the plan |
