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

type ownerCaller struct{}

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
	Close(ctx context.Context, terminal orca.Terminal) error
	Describe(ctx context.Context, row orca.RowRequest) error
}

//sumtype:decl
type Watching interface{ isWatching() }

type NotWatching struct{}

type WatchingIn struct {
	Viewer Viewer
	Runs   *os.Root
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
	Logger     *slog.Logger
}

type Server struct {
	deps     Dependencies
	tokens   *tokenBook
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
	PR      int64  `json:"pr,omitzero"`
}

type Response struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

type RemoteError struct{ Message string }

type QueueError struct {
	Slug mission.Slug
	Err  error
}
