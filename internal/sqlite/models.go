package sqlite

import (
	"database/sql"
	"github.com/MobasirSarkar/beyondsleep/internal/account"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

const (
	causeQueued  = "queued"
	causeUnknown = "unknown"
	logTailLimit = 4 << 10
)

const repoBase = "repo:"

const branchBase = "branch:"

const unknownCost = "unknown"

const timeLayout = time.RFC3339Nano

const (
	schemaVersion   = 5
	readConnections = 4
	databaseMode    = 0o600
	busyTimeoutMS   = 5000
)

const missionColumnsSQL = `m.id, m.slug, m.repo, m.base, m.title, m.why, m.done_when, m.context, m.extra,
	m.deadline, m.budget, m.pace, m.bosses, m.lives_start, m.lives_left, m.state, m.state_data, m.version,
	COALESCE(r.run_id, ''), COALESCE(r.session_id, ''), COALESCE(r.kind, ''), COALESCE(r.started_at, ''), COALESCE(r.slot, 0)`

const missionFromSQL = ` FROM missions m LEFT JOIN open_runs r ON r.mission_id = m.id`

const (
	activeMissionsSQL = "SELECT " + missionColumnsSQL + missionFromSQL +
		" WHERE m.state IN ('queued', 'playing', 'waiting_ci', 'checkpoint', 'resting') ORDER BY m.id"
	endedMissionsSQL = "SELECT " + missionColumnsSQL + missionFromSQL +
		" WHERE m.state IN ('won', 'closed') ORDER BY m.id"
	recentMissionsSQL = "SELECT " + missionColumnsSQL + missionFromSQL + " ORDER BY m.id DESC LIMIT ?"
)

const missionSlugsSQL = "SELECT slug FROM missions"

const maxRecent = 500

const maxPageSize = 1000

const eventColumnsSQL = `id, mission_id, at, from_state, to_state, COALESCE(lives_left, -1), state_data, cause, cause_data`

const maxSlot = 64

const (
	pendingCommits = 64
	maxGroupSize   = 32
)

type eventRow struct {
	mission                               id.Mission
	at                                    time.Time
	from, to, stateData, cause, causeData string
	lives                                 int64
}

type Batch struct {
	NewMissions []NewMission
	Changes     []Change
	RunStarts   []RunStart
	RunEnds     []RunEnd
	BugReports  []BugReport
	NewBudgets  []NewBudget
	Deadlines   []NewDeadline
	Rests       []account.Rest
}

type NewDeadline struct {
	Mission  id.Mission
	Deadline mission.Deadline
}

type NewBudget struct {
	Mission id.Mission
	Budget  money.USD
}

type NewMission struct {
	ID   id.Mission
	File mission.File
	At   time.Time
}

type Change struct {
	Mission   id.Mission
	Expected  Version
	State     engine.State
	LivesLeft mission.Lives
	Cause     engine.Observation
	At        time.Time
}

type RunStart struct {
	Run     id.Run
	Mission id.Mission
	Session id.Session
	Kind    RunKind
	Slot    PlayerSlot
	At      time.Time
}

type RunEnd struct {
	Mission id.Mission
	Exit    RunExit
	Cost    Cost
	At      time.Time
}

type BugReport struct {
	ID      id.Request
	Mission id.Mission
	Run     id.Run
	Body    mission.Text
	At      time.Time
}

type causeData struct {
	Session string     `json:"session,omitzero"`
	Outcome string     `json:"outcome,omitzero"`
	Request string     `json:"request,omitzero"`
	PR      int64      `json:"pr,omitzero"`
	Head    string     `json:"head,omitzero"`
	Checks  []string   `json:"checks,omitzero"`
	LogTail string     `json:"log_tail,omitzero"`
	Goals   []goalData `json:"goals,omitzero"`
	Note    string     `json:"note,omitzero"`
	Budget  string     `json:"budget,omitzero"`
	Until   string     `json:"until,omitzero"`
}

type goalData struct {
	Goal     string `json:"goal"`
	Result   string `json:"result"`
	Evidence string `json:"evidence"`
}

type missionColumns struct {
	slug     string
	repo     string
	base     string
	title    string
	why      string
	doneWhen string
	context  string
	extra    string
	deadline string
	budget   string
	pace     string
	bosses   string
}

type stateData struct {
	Session string   `json:"session,omitzero"`
	Since   string   `json:"since,omitzero"`
	PR      int64    `json:"pr,omitzero"`
	Head    string   `json:"head,omitzero"`
	Unmet   []string `json:"unmet,omitzero"`
	Reason  string   `json:"reason,omitzero"`
	Request string   `json:"request,omitzero"`
	At      string   `json:"at,omitzero"`
	Until   string   `json:"until,omitzero"`
	Note    string   `json:"note,omitzero"`
}

type VersionConflictError struct {
	Mission  id.Mission
	Expected Version
}

type NotFoundError struct{ What string }

type CorruptRowError struct {
	Table string
	Row   string
	Err   error
}

type StoreError struct {
	Operation string
	Err       error
}

type Store struct {
	Writer *Writer
	Reader *Reader
	write  *sql.DB
	read   *sql.DB
}

type Reader struct{ db *sql.DB }

type MissionList struct {
	Missions []Mission
	Corrupt  []*CorruptRowError
}

type RecentLimit struct{ count int }

type SlugSet struct{ slugs map[mission.Slug]struct{} }

type scanner interface {
	Scan(dest ...any) error
}

type missionRow struct {
	id, stateTag, stateData                 string
	runID, sessionID, runKind, runStartedAt string
	livesStart, livesLeft, version, runSlot int64
	columns                                 missionColumns
}

//sumtype:decl
type BugReportLookup interface{ isBugReportLookup() }

type BugReportFound struct{ ID id.Request }

type NoBugReport struct{}

//sumtype:decl
type SessionLookup interface{ isSessionLookup() }

type SessionFound struct{ Session id.Session }

type NoSession struct{}

//sumtype:decl
type EventCursor interface{ isEventCursor() }

type FromStart struct{}

type AfterEvent struct{ Event id.Event }

type PageSize struct{ count int }

type EventPage struct {
	Events  []Event
	Corrupt []*CorruptRowError
	Next    EventCursor
	State   PageState
}

//sumtype:decl
type PageState interface{ isPageState() }

type PageComplete struct{}

type PagePartial struct{}

type StateFact struct {
	Mission id.Mission
	At      time.Time
	To      StateTag
	Lives   LivesAfter
	Before  LivesAfter
}

type RunSpan struct {
	Mission id.Mission
	Run     id.Run
	Kind    RunKind
	Slot    Slot
	Started time.Time
	Ending  RunEnding
}

//sumtype:decl
type RunEnding interface{ isRunEnding() }

type EndedAt struct{ At time.Time }

type StillOpen struct{}

type StateFacts struct {
	Facts   []StateFact
	Corrupt []*CorruptRowError
}

type RunSpans struct {
	Spans   []RunSpan
	Corrupt []*CorruptRowError
}

type eventScan struct {
	id, mission, at, from, to, stateData, cause, causeData string
	lives                                                  int64
}

type runScan struct {
	mission, run, kind, started, ended string
	slot                               int64
}

type Version struct{ number int64 }

type Mission struct {
	ID        id.Mission
	File      mission.File
	State     engine.State
	LivesLeft mission.Lives
	Version   Version
	Run       Run
}

//sumtype:decl
type Run interface{ isRun() }

type NoOpenRun struct{}

type OpenRun struct {
	Run     id.Run
	Session id.Session
	Kind    RunKind
	Slot    Slot
	Started time.Time
}

//sumtype:decl
type Slot interface{ isSlot() }

type PlayerSlot struct{ number int64 }

type NoSlot struct{}

//sumtype:decl
type RunKind interface{ isRunKind() }

type PlayRun struct{}

type CheckpointRun struct{}

//sumtype:decl
type RunExit interface{ isRunExit() }

type ExitFinished struct{}

type ExitCrashed struct{}

type ExitBudgetSpent struct{}

type ExitStopped struct{}

//sumtype:decl
type Cost interface{ isCost() }

type KnownCost struct{ USD money.USD }

type UnknownCost struct{}

type Event struct {
	ID      id.Event
	Mission id.Mission
	At      time.Time
	From    StateTag
	To      EventState
	Lives   LivesAfter
	Cause   Cause
}

type StateTag struct{ name string }

//sumtype:decl
type EventState interface{ isEventState() }

type StateWithData struct{ State engine.State }

type StateTagOnly struct{ Tag StateTag }

//sumtype:decl
type LivesAfter interface{ isLivesAfter() }

type KnownLives struct{ Lives mission.Lives }

type UnknownLives struct{}

//sumtype:decl
type Cause interface{ isCause() }

type Observed struct{ Observation engine.Observation }

type MissionQueued struct{}

type UnknownCause struct{}

type Writer struct {
	db       *sql.DB
	requests chan commitRequest
}

type commitRequest struct {
	batch Batch
	reply chan error
}
