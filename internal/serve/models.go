package serve

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"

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
	KindStart  = "start"
	KindBug    = "bug"
	KindResume = "resume"
	KindDone   = "done"
	StatusOK   = "ok"
	StatusErr  = "error"

	KindPlayerStart   = "player-start"
	KindPlayerRunning = "player-running"
	KindTurnEnded     = "turn-ended"
	KindCost          = "cost"
	KindTabClosed     = "tab-closed"
	KindPlayerQuit    = "player-quit"

	MaxMessageBytes = 256 << 10
	Deadline        = 10 * time.Second
)

type pendingStart struct {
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

type checkpointRun struct {
	pr   repo.PRNumber
	head repo.CommitSHA
}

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
	MissionSpend(ctx context.Context, missionID id.Mission) (money.USD, error)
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
}

type MissionSource interface {
	List(ctx context.Context) (intake.Listing, error)
	Read(ctx context.Context, entry intake.Entry) ([]byte, error)
}

type Viewer interface {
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
	mission    id.Mission
	token      RunToken
	invocation claude.Invocation
	terminal   orca.Terminal
	state      atomic.Pointer[paneStatus]
	costCents  atomic.Int64
	turns      atomic.Int64
	wake       chan struct{}
}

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
	lives   mission.Lives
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
	Worktrees  Worktrees
	Missions   MissionSource
	Folders    Folders
	SocketPath string
	Packs      func() (claude.Packs, error)
	Watching   Watching
	Notifying  Notifying
	Logger     *slog.Logger
}

type Server struct {
	deps     Dependencies
	tokens   *tokenBook
	panes    *paneBook
	running  map[id.Mission]activeRun
	finished chan finishedRun
	asks     chan ownerAsk
	players  sync.WaitGroup
	refused  map[intake.FileName]intake.BlobID
	problem  string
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

type resumeRequest struct {
	slug   mission.Slug
	note   mission.Text
	budget budgetChange
	lives  livesChange
}

type playerStartRequest struct{ token RunToken }

type playerRunningRequest struct {
	token RunToken
	pid   int
}

type turnEndedRequest struct{ token RunToken }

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

//sumtype:decl
type livesChange interface{ isLivesChange() }

type keepLives struct{}

// setLives gives a mission this many lives left, before the resume uses one.
type setLives struct{ lives mission.Lives }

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
	Kind    string `json:"kind"`
	Slug    string `json:"slug,omitzero"`
	File    string `json:"file,omitzero"`
	Token   string `json:"token,omitzero"`
	Problem string `json:"problem,omitzero"`
	Note    string `json:"note,omitzero"`
	Budget  string `json:"budget,omitzero"`
	Lives   string `json:"lives,omitzero"`
	PR      int64  `json:"pr,omitzero"`
	PID     int64  `json:"pid,omitzero"`
	Cost    string `json:"cost,omitzero"`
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
