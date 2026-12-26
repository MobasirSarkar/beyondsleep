# Packs

A pack holds your rules and setup. It is a normal [Claude Code plugin](https://code.claude.com/docs/en/plugins-reference.md) with one extra folder, `beyond/`. Beyond Sleep invents no rule format of its own.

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
```

Every folder is optional. The [template](../template/packs/starter) has a pack to start from.

## How the engine loads packs

For each player run:

| Pack part | How it reaches the player |
|---|---|
| Plugin parts (skills, agents, hooks, commands, MCP servers) | `claude -p --plugin-dir <pack>` |
| `beyond/guidance.md` | Joined across packs, passed with `--append-system-prompt-file` |

Players never run with `--bare`: it turns hooks off, including pack hooks.

Players run unattended with `--permission-mode bypassPermissions`: nothing waits for a person at night. Hooks still run in that mode, so a pack's `PreToolUse` hook that answers `deny` is the hard limit. Put every step a player must never take there.

## Guidance

`guidance.md` replaces what a `CLAUDE.md` does today. Plugins cannot carry a `CLAUDE.md`.

Write each rule as when and why, not as a ritual:

```markdown
- Run the migration check before you push a migration: CI rejects a migration without a down step.
```

Keep it short. Long, always-loaded rule lists cost tokens on every turn and make agents slower and more careful, not more correct.

## The guard is not the hard limit

The starter pack's guard is a `PreToolUse` hook. It reads each shell command and blocks what `hooks/guard.json` names, plus pushes to protected branches and tags. If it cannot read its rules or `python3` is missing, it blocks every shell command.

It stops honest mistakes. An agent that writes a script and runs it gets past any hook that reads commands. The hard limit is credentials: the identity the arena uses must not be able to do the step at all. For example, give the arena its own GitHub identity, protect `main` on GitHub, and let only your identity get deploy credentials from your cloud provider.

## Boss levels

Not built yet. A boss level will be a step that cannot be undone, such as a release: a player asks for it, and you approve it in the morning.

Until then the engine refuses a mission with `boss:` and a pack with `beyond/bosses.yaml`, because their deny rules would do nothing. Block such a step in the guard, and do it yourself after the merge.

## Traps

| Trap | Effect | What the engine does |
|---|---|---|
| `--bare` | Turns off all hooks | Never used for players |
| Folder trust | Project `allow` rules wait until the folder is trusted; `deny` rules apply at once | Carries rules in packs, not in project files |
| `--max-budget-usd` | A client-side estimate; spend can pass it | Treated as a backstop, not as the plan |
