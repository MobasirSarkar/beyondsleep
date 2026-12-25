package engine

import (
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

const maxCheckNameLength = 200

const ciLogLimit = 16 << 10

// MaxRunningWork keeps an event small; a player rarely runs ten at once.
const MaxRunningWork = 50

// A run with less than this left would stop before it does useful work.
const minRunCents = 100

//sumtype:decl
type Action interface{ isAction() }

type StartPlayer struct{ Session id.Session }

type ResumePlayer struct {
	Session id.Session
	Message ResumeMessage
}

type StopPlayer struct{ Session id.Session }

//sumtype:decl
type ResumeMessage interface{ isResumeMessage() }

type CIFailed struct{ Log CILog }

type EngineRestarted struct{}

// PullRequestMissing asks a player that ended its turn with nothing to show
// to finish. It is sent once; ending that run the same way stops the mission.
type PullRequestMissing struct{}

type SetupFixed struct{ Note mission.Text }

// UsageRestored resumes a player whose Claude account hit its usage limit,
// once an account has usage again.
type UsageRestored struct{}

// Restack moves a pull request off the branch of a mission that has merged.
type Restack struct {
	PR     repo.PRNumber
	Parent mission.Slug
	Head   repo.CommitSHA
	Onto   repo.Branch
}

type FailedChecks []CheckName

type CheckName struct{ text string }

type CILog struct{ tail string }

// LastRed is the last commit whose red CI the player was resumed to fix.
//
//sumtype:decl
type LastRed interface{ isLastRed() }

type NeverRed struct{}

type RedAt struct{ Head repo.CommitSHA }

// RunStart is a run of a mission and what started it.
type RunStart struct {
	At    time.Time
	Cause Observation
}

// RunStarts are a mission's runs since the owner last resumed it, newest first.
type RunStarts []RunStart

type Input struct {
	State       State
	Deadline    mission.Deadline
	Left        money.USD
	LastRed     LastRed
	Starts      RunStarts
	Observation Observation
	Now         time.Time
}

type Decision struct {
	State   State
	Actions []Action
}

type UnexpectedObservationError struct {
	State       State
	Observation Observation
}

type UnknownStateError struct{ State State }

type MissingDeadlineError struct{ State State }

type NotResumableError struct{ Why string }

type NotDoneError struct{ Why string }

type UnknownWorkError struct{ Kind string }

//sumtype:decl
type Observation interface{ isObservation() }

type SlotOpen struct{ Session id.Session }

type SlotsFull struct{}

type PlayerActive struct{}

// PlayerWaiting is a player that ended its turn while its own background work
// still runs and before it opened a pull request. Claude wakes it when the
// work ends.
type PlayerWaiting struct{ Work RunningWork }

// RunningWork is the background work of a player whose turn has ended.
type RunningWork []WorkKind

type WorkKind struct{ name string }

type PlayerExited struct {
	Outcome     Outcome
	PullRequest PullRequest
}

type CIPending struct{}

type CIRed struct {
	Head   repo.CommitSHA
	Checks FailedChecks
	Log    CILog
}

type CIGreen struct{ Head repo.CommitSHA }

// ParentOpen is green CI on a pull request stacked on another mission's
// branch whose pull request has not merged: it cannot merge yet, so it waits.
type ParentOpen struct{}

// ParentMerged says the mission a pull request is stacked on has merged. Head
// is that mission's head when it merged; Onto is the branch it merged into.
type ParentMerged struct {
	Parent mission.Slug
	Head   repo.CommitSHA
	Onto   repo.Branch
}

type PlayerLost struct{}

// RestOver says a Claude account has usage again; StillResting says none has.
type RestOver struct{}

type StillResting struct{}

type ResumeAsked struct {
	Session id.Session
	Note    mission.Text
	Budget  money.USD
}

// DoneAsked carries a pull request the owner merged by hand. Serve checks on
// GitHub that it is merged and comes from the mission's branch.
type DoneAsked struct {
	PR   repo.PRNumber
	Head repo.CommitSHA
	Note mission.Text
}

// CloseAsked ends a mission the owner finished or dropped without a win.
type CloseAsked struct{ Note mission.Text }

//sumtype:decl
type Outcome interface{ isOutcome() }

type Finished struct{}

type Crashed struct{}

type BudgetSpent struct{}

type BugReported struct{ Request id.Request }

// UsageLimited is a run stopped by its Claude account's usage limit, which
// lifts at Until. It is the account's limit, not the player's fault.
type UsageLimited struct{ Until time.Time }

//sumtype:decl
type PullRequest interface{ isPullRequest() }

type PullRequestOpened struct {
	PR   repo.PRNumber
	Head repo.CommitSHA
}

type NoPullRequest struct{}

//sumtype:decl
type StuckReason interface{ isStuckReason() }

type StuckNoPullRequest struct{}

type StuckCrashed struct{}

type StuckBudgetSpent struct{}

type StuckBugReported struct{ Request id.Request }

type StuckDeadline struct{ At time.Time }

// StuckStillRed is a player that was given a red commit and ended its turn
// without pushing another one. Resuming it again would only repeat that turn.
type StuckStillRed struct{ Head repo.CommitSHA }

//sumtype:decl
type State interface{ isState() }

type Queued struct{ Since time.Time }

type Playing struct {
	Session id.Session
	Since   time.Time
}

// Waiting is a player between turns: its background work still runs, so its
// run stays open and keeps its slot.
type Waiting struct {
	Session id.Session
	Since   time.Time
	Work    RunningWork
}

type WaitingCI struct {
	Session id.Session
	PR      repo.PRNumber
	Head    repo.CommitSHA
}

type Won struct {
	PR   repo.PRNumber
	Head repo.CommitSHA
}

type Stuck struct{ Reason StuckReason }

// Resting waits for a Claude account with usage left, then resumes the same session.
type Resting struct {
	Session id.Session
	Until   time.Time
}

// Closed is a mission the owner ended without a win. Its worktree is removed.
type Closed struct{ Note mission.Text }
