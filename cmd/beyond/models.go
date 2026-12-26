package main

import (
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

const (
	commandBoard       = "board"
	defaultBoardConfig = "board.yaml"
	defaultListen      = "127.0.0.1:7777"
	shutdownGrace      = 5 * time.Second
)

const (
	commandInit   = "init"
	commandDoctor = "doctor"
	commandServe  = "serve"
	commandStart  = "start"
	commandStatus = "status"
	commandRecap  = "recap"
	commandBug    = "bug"
	commandWatch  = "watch"
	commandResume = "resume"
	commandDone   = "done"
	commandEvents = "events"
	commandPushed = "pushed"

	commandPlayer      = "player"
	commandTurnEnded   = "turn-ended"
	commandTurnStarted = "turn-started"
	commandStatusLine  = "status-line"

	// Claude puts its whole last message in the Stop hook input.
	hookInputBytes  = 1 << 20
	quitDetailBytes = 2 << 10
)

const usageText = `
usage:
  beyond init --repo <owner/name> <folder> write a new base repo from the template
         [--repo <owner/name> ...]         more repos for missions to work on
  beyond doctor                           check this machine and base repo, and say what to fix
  beyond serve [--config beyond.yaml]     run the engine (arena, Linux only)
  beyond start <mission.md>               queue a mission (paths stay inside the current folder)
  beyond status [--config beyond.yaml]    list recent missions
         [--json] [--since <event id>] [--limit 500]
  beyond recap [--config beyond.yaml]     print the recap
  beyond resume <mission> <what was fixed> resume a stuck mission
         [--budget <usd>]                  raise the mission's total budget
         [--by <time>]                     set a new deadline
  beyond done [--pr <n>] <mission> <why>  end a mission: won by a PR you merged, or closed without one
  beyond events [--after <event id>]      print each mission change, push and merge as it happens
  beyond pushed <repo> <branch> <commit>  report a push GitHub cannot see (a git hook runs this)
  beyond bug <problem>                    report a broken setup (players only)
  beyond watch <run log>                  print a running player's log (Orca tabs run this)
  beyond player --socket <path> <token>   run a player's Claude Code (Orca tabs run this)
  beyond turn-ended                       tell serve a turn ended (the player's Stop hook)
  beyond turn-started                     tell serve a turn started (its UserPromptSubmit hook)
  beyond status-line                      report the player's cost (its status line)
  beyond board [--config board.yaml]      open the Mission Board (laptop)
         [--listen 127.0.0.1:7777]
`

const initNextSteps = `Base repo written to %s. Nothing has started.

1. Read packs/starter/hooks/guard.json: the commands no player may run.
2. Put your rules in packs/starter/beyond/guidance.md and your notes in knowledge/.
3. Rewrite missions/drafts/example.md into a small first goal.
4. Commit, and push main to a private GitHub repo.
5. On the Linux machine that runs the players, clone it, run "beyond doctor" inside it, fix what it names, then run "beyond serve".
6. Move the draft to missions/, commit and push, then run "git pull --ff-only" in that clone. The mission starts within a minute and spends money.

An AI agent can do all of this with you: https://github.com/MobasirSarkar/beyondsleep/blob/main/GUIDE.md
`

const (
	stateFolderName  = "beyond"
	databaseName     = "beyond.db"
	socketName       = "beyond.sock"
	runsFolder       = "runs"
	defaultConfig    = "beyond.yaml"
	stateFolderMode  = 0o700
	maxConfigBytes   = 64 << 10
	socketEnv        = "BEYOND_SOCKET"
	runTokenEnv      = "BEYOND_RUN_TOKEN"
	stateHomeEnv     = "XDG_STATE_HOME"
	fallbackStateDir = ".local/state"
)

const (
	recapWindow  = 24 * time.Hour
	statusRecent = 50
)

const (
	claudeBinary = "claude"
	ghBinary     = "gh"
	gitBinary    = "git"
	pythonBinary = "python3"
)

const defaultEventPage = 500

type UsageError struct{ Message string }

type snapshot struct {
	settings config.Config
	missions []sqlite.Mission
	corrupt  []*sqlite.CorruptRowError
	bugs     map[id.Request]mission.Text
}

type statusOptions struct {
	json  bool
	since string
	limit int
}
