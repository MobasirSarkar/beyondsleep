# Setup guide for an AI agent

You are setting up Beyond Sleep for the person you work with. Follow the steps in order, run the commands yourself, and go on when a step's check passes. You never need to read or change the engine's code.

Beyond Sleep runs Claude Code on written goals ("missions") without anyone watching. A mission ends as a pull request with green CI, which the person reviews and merges.

## Rules for you

- **Ask only what is listed under "Ask first".** Settle the rest yourself.
- **Logins belong to the person.** When a login is missing, give them the command, wait, then check again. Never ask for a password, token or key, and never write one into a file.
- **Nothing starts without a clear yes.** Missions run unattended with permission prompts off and spend the person's Claude usage. Moving a file into `missions/` on `main` is what starts one.
- **Do not loosen `packs/starter/hooks/guard.json`.** You may add commands to block.
- **Do not overwrite an existing setup.** If `beyond.yaml` or a `beyond-serve` service exists, run `beyond doctor` in that base repo and repair what it names.
- When a command fails in a way this guide does not cover, show the person the error. Do not work around it.

## Ask first

Ask these together, once:

1. Which GitHub repos should missions work on? They need CI that runs on pull requests.
2. Which machine runs the players? It must be Linux and stay on. This one is fine if it is Linux. From a Mac, it is a Linux machine or VM you can reach with `ssh`.
3. How much may one mission spend at most, in US dollars? Suggest 10.
4. What should the private repo that holds their missions be called? Suggest `beyond-base`.

Steps 1 to 6 run on the machine from question 2. Over `ssh`, run them in a login shell so that `PATH` is complete.

## 1. Install the tools

Check each one, and install what is missing with the system's package manager or the tool's own instructions. Ask before you use `sudo`. If it wants a password, give the person the full command to run in their own terminal, wait, then check again.

| Tool | Check | If missing |
|---|---|---|
| Git | `git --version` | package `git` |
| GitHub CLI | `gh --version` | https://cli.github.com |
| Claude Code | `claude --version` | https://code.claude.com/docs/en/setup |
| Python 3 | `python3 --version` | package `python3` |
| Go 1.21 or later | `go version` | https://go.dev/doc/install |

Beyond Sleep needs Go 1.27.5. With Go 1.21 or later, the install command in step 2 downloads it by itself. If you unpacked Go into `/usr/local/go`, add `/usr/local/go/bin` to `PATH`.

## 2. Install Beyond Sleep

```sh
mkdir -p ~/.local/bin
GOTOOLCHAIN=auto GOBIN="$HOME/.local/bin" go install github.com/MobasirSarkar/beyondsleep/cmd/beyond@main
export PATH="$HOME/.local/bin:$PATH"
```

Check: `command -v beyond` prints a path. If each of your commands runs in a new shell, repeat the `export` line in each one that uses `beyond`.

## 3. Sign in

| Check | If it fails, the person runs |
|---|---|
| `gh auth status` | `gh auth login` |
| `claude auth status` shows `"loggedIn": true` | `claude auth login` |

Then let Git use the GitHub login:

```sh
gh auth setup-git
```

If `git config --global user.name` or `user.email` prints nothing, ask the person which name and email their commits should carry, and set both. On GitHub, `<id>+<login>@users.noreply.github.com` keeps their address private.

## 4. Create the base repo

The base repo holds their missions, rules and knowledge. Replace the repos and `beyond-base` with their answers, here and in the publish step, and repeat `--repo` for each repo:

```sh
cd ~
beyond init --repo your-org/api --repo your-org/web beyond-base
cd beyond-base
```

`init` also makes it a Git repo on the branch `main`.

Then fill it in for them:

| File | What you do |
|---|---|
| `beyond.yaml` | Set `max_budget_usd` to their answer. Leave `players: 1` for the first week. |
| `packs/starter/beyond/guidance.md` | Read the README, the `CLAUDE.md` or `AGENTS.md`, and the CI config of each repo. Add up to ten rules a player would otherwise get wrong, each with its reason. Players see a repo's own `CLAUDE.md` already, so do not repeat it. |
| `packs/starter/hooks/guard.json` | Add the commands that deploy, migrate or delete live data in these repos. |
| `knowledge/` | Add a note only for something you found that the code does not say. `knowledge/README.md` has the format. An empty folder is fine. |
| `missions/drafts/example.md` | Leave it until step 6. |

Check: `python3 -I packs/starter/hooks/knowledge.py check` says every note can load.

Publish it as a **private** repo:

```sh
git add -A
git commit -m "Beyond Sleep base repo"
gh repo create beyond-base --private --source . --push
```

## 5. Check, then run it

```sh
beyond doctor
```

It prints one line for each check. Do what each `fix` line says and run it again until none is left. Show the person each `warn` line and what it means for them.

Then install two services: the engine, and a timer that pulls the base repo each minute. Run this inside the base repo:

```sh
base=$(pwd)
units="$HOME/.config/systemd/user"
mkdir -p "$units"

cat > "$units/beyond-serve.service" <<EOF
[Unit]
Description=Beyond Sleep engine

[Service]
WorkingDirectory=$base
Environment="PATH=$PATH"
ExecStart=$(command -v beyond) serve
Restart=on-failure
RestartSec=30

[Install]
WantedBy=default.target
EOF

cat > "$units/beyond-pull.service" <<EOF
[Unit]
Description=Pull the Beyond Sleep base repo

[Service]
Type=oneshot
WorkingDirectory=$base
Environment="PATH=$PATH"
ExecStart=/bin/sh -ec 'before=\$\$(git rev-parse HEAD:beyond.yaml); git pull --ff-only --quiet origin main; [ "\$\$before" = "\$\$(git rev-parse HEAD:beyond.yaml)" ] || systemctl --user --no-block restart beyond-serve.service'
EOF

cat > "$units/beyond-pull.timer" <<EOF
[Unit]
Description=Pull the Beyond Sleep base repo each minute

[Timer]
OnBootSec=1min
OnUnitActiveSec=1min

[Install]
WantedBy=timers.target
EOF

systemctl --user daemon-reload
systemctl --user enable --now beyond-serve.service beyond-pull.timer
loginctl enable-linger "$USER"
```

`enable-linger` keeps both running after the person logs out.

Check:

```sh
systemctl --user is-active beyond-serve.service beyond-pull.timer
systemctl --user start beyond-pull.service && echo pulled
journalctl --user -u beyond-serve.service -n 20 --no-pager
```

Both are `active`, the pull works, and the log has no error.

## 6. The first mission

1. Find a small, real improvement in one of their repos that a test can prove, or ask for one. Something a person would finish in an hour.
2. Write it into a new file, `missions/drafts/<short-name>.md`, in the shape of `missions/drafts/example.md`, then delete the example. The fields are in https://raw.githubusercontent.com/MobasirSarkar/beyondsleep/main/docs/missions.md.
3. Show the person the mission, its budget and its deadline, and ask: "Shall I start it?"
4. Only after a yes:

```sh
mv missions/drafts/<short-name>.md missions/
git add -A
git commit -m "Start <short-name>"
git push
```

Check: `beyond status` lists the mission within two minutes.

## 7. Hand over

Tell the person, in a few lines:

- what runs, on which machine, and where the base repo is
- which `warn` lines from `beyond doctor` are left
- the commands they need:

| They want to | They run, on that machine |
|---|---|
| See what is going on | `beyond status` |
| Read what happened in the last day | `beyond recap` |
| Continue a stuck mission after fixing the cause | `beyond resume <mission> "<what was fixed>"` |
| End a mission | `beyond done <mission> "<why>"` |
| Stop everything | `systemctl --user stop beyond-serve.service` |

- how to plan more work: in the base repo, start `claude --plugin-dir packs/starter` and ask it to plan missions
- that they review and merge the pull requests themselves

## Later

| Task | Do this |
|---|---|
| Update | When no mission is playing: stop `beyond-serve`, copy `~/.local/state/beyond` to a backup, run step 2 again, start it. An update can change the database, and only the backup undoes that. |
| Add a repo | Add it to `repos` in `beyond.yaml`, run `beyond doctor`, commit and push. The timer restarts the engine, and running missions resume. |
| Something is wrong | `beyond doctor` first, then `journalctl --user -u beyond-serve.service -n 100 --no-pager` |
| Remove it | `systemctl --user disable --now beyond-serve.service beyond-pull.timer`, then delete the three unit files. Ask before you delete `~/.local/state/beyond`: it holds the history and unmerged worktrees. |
