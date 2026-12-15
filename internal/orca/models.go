package orca

import (
	"errors"
	"regexp"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

const outputLimit = 1 << 20

// Orca waits this long for a running agent to take a sent prompt.
const submitWaitSeconds = "10"

// Orca lists a worktree made by plain git only after its next scan: up to 4 s
// on a laptop and 20-30 s on the arena. Listing does not force a scan.
const (
	listEvery = 2 * time.Second
	listWait  = time.Minute
)

var ErrWorktreeNotListed = errors.New("orca has not listed the worktree yet")

var (
	safeWord   = regexp.MustCompile(`^[A-Za-z0-9/._-]+$`)
	safeHandle = regexp.MustCompile(`^term_[A-Za-z0-9-]+$`)
	safeRepoID = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
)

type Viewer struct {
	cli    string
	beyond string
	env    []string
}

type OpenRequest struct {
	Clone    string
	Worktree string
	Title    string
	Command  TabCommand
}

// TabCommand is the beyond command an Orca tab runs.
//
//sumtype:decl
type TabCommand interface{ isTabCommand() }

// WatchLog prints a headless player's run log.
type WatchLog struct{ Path string }

// RunPlayer runs Claude Code itself in the tab, for the run that holds Token.
type RunPlayer struct {
	Socket string
	Token  string
}

type Terminal struct{ handle string }

type RowRequest struct {
	Clone     string
	Worktree  string
	Name      string
	Note      string
	Status    Status
	PR        PRLink
	Attention Attention
}

type Status struct{ id string }

var (
	Todo       = Status{id: "todo"}
	InProgress = Status{id: "in-progress"}
	InReview   = Status{id: "in-review"}
)

//sumtype:decl
type PRLink interface{ isPRLink() }

type LinkPR struct{ PR repo.PRNumber }

// KeepPR leaves the row's PR link as it is, so a resumed player keeps its badge.
type KeepPR struct{}

//sumtype:decl
type Attention interface{ isAttention() }

// NeedsOwner marks the row unread, so the owner sees the mission waits on them.
type NeedsOwner struct{}

// NoAttention leaves the unread mark alone; only the owner clears it.
type NoAttention struct{}

type ViewError struct {
	Step string
	Err  error
}

type reply struct {
	OK     bool        `json:"ok"`
	Result replyResult `json:"result"`
	Error  replyError  `json:"error"`
}

type replyError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type replyResult struct {
	Repo              replyRepo       `json:"repo"`
	Terminal          replyTerminal   `json:"terminal"`
	Worktrees         []replyWorktree `json:"worktrees"`
	Accounts          []replyAccount  `json:"accounts"`
	ActiveAccountID   string          `json:"activeAccountId"`
	SystemDefaultHome string          `json:"systemDefaultHome"`
}

type replyAccount struct {
	ID   string `json:"id"`
	Home string `json:"home"`
}

type replyWorktree struct {
	Path string `json:"path"`
}

type replyRepo struct {
	ID string `json:"id"`
}

type replyTerminal struct {
	Handle string `json:"handle"`
}
