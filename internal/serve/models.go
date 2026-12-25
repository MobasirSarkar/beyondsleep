package serve

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/account"
	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/intake"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/notify"
	"github.com/MobasirSarkar/beyondsleep/internal/orca"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/dirusers"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

const (
	viewCloseWait = 10 * time.Second
	rowWait       = 10 * time.Second
	logMode       = 0o600
	logSuffix     = ".jsonl"
)

const (
	// beyond player in a new tab asks for its invocation within this time, or the run crashed.
	playerStartWait = 2 * time.Minute
	// A prompt sent into a tab stays under this; a longer one goes to messageFile.
	maxSentBytes = 16 << 10
	messageFile  = ".beyond-message.md"
	// One wake is enough: the run rereads the whole pane state each time it wakes.
	wakeBuffer = 1
)

const (
	tickEvery        = 30 * time.Second
	accountsEvery    = 5 * time.Minute
	usageCheckEvery  = time.Minute
	cleanupEvery     = 10 * time.Minute
	finishedBuffer   = 64
	shutdownDeadline = 2 * time.Minute
)

const (
	socketMode     = 0o600
	maxConnections = 16
	maxPerCaller   = 4
	requestWait    = 2 * time.Second
	acceptBackoff  = time.Second
	askWait        = 5 * time.Second
)

const (
	branchesEvery = 15 * time.Second
	branchesWait  = 10 * time.Second
	aliveEvery    = 15 * time.Second
	streamPage    = 500
	// Streams stay open, so they have their own limit and leave the request slots free.
	maxStreams = 16
)

const (
	KindStart  = "start"
	KindBug    = "bug"
	KindResume = "resume"
	KindDone   = "done"
	StatusOK   = "ok"
	StatusErr  = "error"

	KindSubscribe = "subscribe"
	KindPushed    = "pushed"

	KindPlayerStart   = "player-start"
	KindPlayerRunning = "player-running"
	KindTurnEnded     = "turn-ended"
	KindTurnStarted   = "turn-started"
	KindCost          = "cost"
	KindTabClosed     = "tab-closed"
	KindPlayerQuit    = "player-quit"

	MaxMessageBytes = 256 << 10
	Deadline        = 10 * time.Second
)

type pendingStart struct {
	account account.Choice
	mission sqlite.Mission
	run     id.Run
	session id.Session
	kind    sqlite.RunKind
	slot    sqlite.PlayerSlot
	token   RunToken
	budget  money.USD
	work    work
}

//sumtype:decl
type work interface{ isWork() }

type newPlay struct{}

type resumePlay struct{ message engine.ResumeMessage }

//sumtype:decl
type caller interface{ isCaller() }

type ownerCaller struct {
	pid       int
	namespace sandbox.Namespace
}

type playerCaller struct{ namespace sandbox.Namespace }

type Store interface {
	ActiveMissions(ctx context.Context) (sqlite.MissionList, error)
	MissionSlugs(ctx context.Context) (sqlite.SlugSet, error)
	BugReportForRun(ctx context.Context, run id.Run) (sqlite.BugReportLookup, error)
	MissionBySlug(ctx context.Context, slug mission.Slug) (sqlite.Mission, error)
	LastPlaySession(ctx context.Context, missionID id.Mission) (sqlite.SessionLookup, error)
	LastRed(ctx context.Context, missionID id.Mission) (engine.LastRed, error)
	RunStarts(ctx context.Context, missionID id.Mission) (engine.RunStarts, error)
	MissionSpend(ctx context.Context, missionID id.Mission) (money.USD, error)
	EndedMissions(ctx context.Context) (sqlite.MissionList, error)
	AccountRests(ctx context.Context) (account.Rests, error)
	StreamAfter(ctx context.Context, cursor sqlite.EventCursor, size sqlite.PageSize) (sqlite.StreamPage, error)
	LatestEvent(ctx context.Context) (sqlite.EventCursor, error)
	Changed() <-chan struct{}
	Commit(ctx context.Context, batch sqlite.Batch) error
}

type Players interface {
	Run(ctx context.Context, invocation claude.Invocation, started func(sandbox.Namespace)) (claude.Result, error)
}

type CI interface {
	PullRequest(ctx context.Context, fullName repo.FullName, branch repo.Branch) (engine.PullRequest, error)
	Checks(ctx context.Context, fullName repo.FullName, pr repo.PRNumber) (github.CIStatus, error)
	FailedLog(ctx context.Context, fullName repo.FullName, run github.ActionsRun) (string, error)
	DefaultBranch(ctx context.Context, fullName repo.FullName) (repo.Branch, error)
	PRState(ctx context.Context, fullName repo.FullName, pr repo.PRNumber) (github.PRState, error)
	Base(ctx context.Context, fullName repo.FullName, pr repo.PRNumber) (repo.Branch, error)
}

type Branches interface {
	BranchHeads(ctx context.Context, requests []github.BranchRequest) ([]github.BranchHead, error)
}

// branchFollower is what the branch loop saw last. Only that loop uses it.
type branchFollower struct {
	requests []github.BranchRequest
	seen     map[repo.Name]sqlite.BranchHead
	problem  string
}

type MissionSource interface {
	List(ctx context.Context) (intake.Listing, error)
	Read(ctx context.Context, entry intake.Entry) ([]byte, error)
}

type Viewer interface {
	ClaudeAccounts(ctx context.Context) (account.List, error)
	Open(ctx context.Context, request orca.OpenRequest) (orca.Terminal, error)
	Send(ctx context.Context, terminal orca.Terminal, text string) error
	Close(ctx context.Context, terminal orca.Terminal) error
	Describe(ctx context.Context, row orca.RowRequest) error
}

type Notifier interface {
	Send(ctx context.Context, notice notify.Notice) error
}

//sumtype:decl
type Notifying interface{ isNotifying() }

type NotNotifying struct{}

type NotifyingWith struct{ Notifier Notifier }

//sumtype:decl
type Watching interface{ isWatching() }

type NotWatching struct{}

type WatchingIn struct {
	Viewer  Viewer
	Runs    *os.Root
	Players PlayerView
}

//sumtype:decl
type PlayerView interface{ isPlayerView() }

// PlayersInLog runs players headless and shows their run log in the tab.
type PlayersInLog struct{}

// PlayersInTab runs Claude Code itself in the tab through `beyond player`.
// Beyond is the absolute path of the beyond binary.
type PlayersInTab struct{ Beyond string }

type tabPlayers struct {
	viewer Viewer
	beyond string
}

// pane is a player's Claude Code in an Orca tab. It lives across runs: a
// resumed mission gets its next prompt in the same tab.
type pane struct {
	account    account.Choice
	mission    id.Mission
	token      RunToken
	invocation claude.Invocation
	terminal   orca.Terminal
	state      atomic.Pointer[paneStatus]
	costCents  atomic.Int64
	turn       atomic.Pointer[turnMark]
	wake       chan struct{}
}

// turnMark counts the turns Claude has ended and says what it does now.
type turnMark struct {
	ended int64
	state turnState
}

//sumtype:decl
type turnState interface{ isTurnState() }

type turnRunning struct{}

type turnOver struct{ work engine.RunningWork }

// turnWaiting is a turn that is over in a run that goes on: Claude wakes when
// its work ends.
type turnWaiting struct{ work engine.RunningWork }

type paneStatus struct{ state paneState }

//sumtype:decl
type paneState interface{ isPaneState() }

// paneWaiting: the tab is open and beyond player has not asked for its invocation.
type paneWaiting struct{}

type paneClaimed struct{}

type paneRunning struct {
	process   *os.Process
	namespace sandbox.Namespace
}

type paneClosed struct{}

type paneQuit struct{ detail string }

type paneBook struct {
	current atomic.Pointer[map[RunToken]*pane]
}

type paneResume struct {
	pane    *pane
	message engine.ResumeMessage
}

type paneTurn struct {
	mission  sqlite.Mission
	usage    usageCheck
	pane     *pane
	run      id.Run
	budget   money.USD
	baseline int64
	turns    int64
	viewer   Viewer
}

//sumtype:decl
type view interface{ isView() }

type noView struct{}

type liveView struct {
	viewer   Viewer
	runs     *os.Root
	log      *os.File
	name     string
	terminal orca.Terminal
}

// logView keeps the run log when Orca has no tab for it, so `beyond watch` still works.
type logView struct {
	runs *os.Root
	log  *os.File
	name string
}

type rowSource struct {
	mission sqlite.Mission
	state   engine.State
}

type rowPaths struct {
	clone    string
	worktree string
}

type rowFacts struct {
	spent money.USD
	zone  *time.Location
}

type invocationRequest struct {
	start    pendingStart
	target   config.Repo
	worktree gitwork.Worktree
	base     repo.Branch
}

type prepared struct {
	invocation claude.Invocation
	worktree   gitwork.Worktree
	request    invocationRequest
}

type Worktrees interface {
	Prepare(ctx context.Context, request gitwork.WorktreeRequest) (gitwork.Worktree, error)
	Remove(ctx context.Context, name repo.Name, slug mission.Slug, how gitwork.Removal) error
	Dir(slug mission.Slug) string
	Clone(name repo.Name) string
}

type Folders interface {
	Find(dir string) (dirusers.Use, error)
}

type Dependencies struct {
	Config     config.Config
	Store      Store
	Players    Players
	CI         CI
	Branches   Branches
	Worktrees  Worktrees
	Missions   MissionSource
	Folders    Folders
	SocketPath string
	Packs      func() (claude.Packs, error)
	Watching   Watching
	Notifying  Notifying
	Logger     *slog.Logger
	// ClaudeHome is the config home Claude uses when Orca chooses no account.
	ClaudeHome string
}

type Server struct {
	deps     Dependencies
	tokens   *tokenBook
	panes    *paneBook
	running  map[id.Mission]activeRun
	finished chan finishedRun
	asks     chan ownerAsk
	streams  chan struct{}
	players  sync.WaitGroup
	refused  map[intake.FileName]intake.BlobID
	problem  string
	accounts accountBook
	cleaned  time.Time
}

// accountBook is the serve loop's view of the Claude accounts. Only the loop
// reads or writes it.
type accountBook struct {
	list   account.List
	listed time.Time
	rests  account.Rests
	logged string
}

// usageCheck finds a run's transcript, and counts only replies after began,
// so an old limit in a resumed session is not read as a new one.
type usageCheck struct {
	path  string
	began time.Time
}

type activeRun struct {
	run    id.Run
	kind   sqlite.RunKind
	slot   sqlite.PlayerSlot
	token  RunToken
	cancel context.CancelFunc
}

type finishedRun struct {
	mission id.Mission
	run     id.Run
	kind    sqlite.RunKind
	result  claude.Result
	account account.Choice
	usage   claude.Usage
}

//sumtype:decl
type socketRequest interface{ isSocketRequest() }

type startRequest struct {
	slug mission.Slug
	raw  []byte
}

type bugRequest struct {
	token   RunToken
	problem mission.Text
}

type subscribeRequest struct{ start streamStart }

//sumtype:decl
type streamStart interface{ isStreamStart() }

type startNow struct{}

type startAfter struct{ event id.Event }

type pushedRequest struct {
	repo   repo.Name
	branch repo.Branch
	commit repo.CommitSHA
}

// afterReply says what the connection does once its request is answered.
//
//sumtype:decl
type afterReply interface{ isAfterReply() }

type hangUp struct{}

type sendEvents struct{ start streamStart }

type SubscribeOptions struct {
	SocketPath string
	After      string
}

type resumeRequest struct {
	slug     mission.Slug
	note     mission.Text
	budget   budgetChange
	deadline deadlineChange
}

//sumtype:decl
type deadlineChange interface{ isDeadlineChange() }

type keepDeadline struct{}

// moveDeadline holds the owner's --by text; it is read against the clock when
// the resume runs.
type moveDeadline struct{ by string }

type playerStartRequest struct{ token RunToken }

type playerRunningRequest struct {
	token RunToken
	pid   int
}

type turnEndedRequest struct {
	token RunToken
	work  engine.RunningWork
}

type turnStartedRequest struct{ token RunToken }

type costRequest struct {
	token RunToken
	cost  money.USD
}

type tabClosedRequest struct{ token RunToken }

type playerQuitRequest struct {
	token  RunToken
	detail mission.Text
}

//sumtype:decl
type budgetChange interface{ isBudgetChange() }

type keepBudget struct{}

type raiseBudget struct{ total money.USD }

// Requests that change a mission's state go through the serve loop.
//
//sumtype:decl
type ownerRequest interface{ isOwnerRequest() }

type ownerAsk struct {
	request ownerRequest
	reply   chan Response
}

type doneRequest struct {
	slug mission.Slug
	pr   repo.PRNumber
	note mission.Text
}

// closeRequest ends a mission with no pull request: the owner finished or
// dropped the work by hand.
type closeRequest struct {
	slug mission.Slug
	note mission.Text
}

type callerCounts struct {
	lock   sync.Mutex
	counts map[sandbox.Namespace]int
}

type step struct {
	mission  sqlite.Mission
	left     money.USD
	decision engine.Decision
	batch    sqlite.Batch
	starts   []pendingStart
}

type RunToken struct{ text string }

type runRef struct {
	Mission   id.Mission
	Run       id.Run
	Namespace sandbox.Namespace
}

type tokenBook struct {
	current atomic.Pointer[map[RunToken]runRef]
}

//sumtype:decl
type tokenLookup interface{ isTokenLookup() }

type tokenKnown struct{ ref runRef }

type tokenUnknown struct{}

type Request struct {
	Kind    string   `json:"kind"`
	Slug    string   `json:"slug,omitzero"`
	File    string   `json:"file,omitzero"`
	Token   string   `json:"token,omitzero"`
	Work    []string `json:"work,omitzero"`
	Problem string   `json:"problem,omitzero"`
	Note    string   `json:"note,omitzero"`
	Budget  string   `json:"budget,omitzero"`
	By      string   `json:"by,omitzero"`
	PR      int64    `json:"pr,omitzero"`
	PID     int64    `json:"pid,omitzero"`
	Cost    string   `json:"cost,omitzero"`
	After   string   `json:"after,omitzero"`
	Repo    string   `json:"repo,omitzero"`
	Branch  string   `json:"branch,omitzero"`
	Commit  string   `json:"commit,omitzero"`
}

// Response answers a socket request. Dir, Args and Env answer player-start:
// how beyond player starts Claude.
type Response struct {
	Status  string   `json:"status"`
	Message string   `json:"message"`
	Dir     string   `json:"dir,omitzero"`
	Args    []string `json:"args,omitzero"`
	Env     []string `json:"env,omitzero"`
}

type RemoteError struct{ Message string }

type QueueError struct {
	Slug mission.Slug
	Err  error
}

// startPoint is where a mission's worktree starts, or that it must wait.
//
//sumtype:decl
type startPoint interface{ isStartPoint() }

type ownBase struct{}

type stackOn struct {
	parent mission.Slug
	branch repo.Branch
}

type waitFor struct{ missions []mission.Slug }

//sumtype:decl
type parentStanding interface{ isParentStanding() }

type parentNotWon struct{}

type parentOpen struct{}

type parentDone struct{}
