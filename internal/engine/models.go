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

type StartCheckpoint struct {
	PR   repo.PRNumber
	Head repo.CommitSHA
}

type StopCheckpoint struct{}

//sumtype:decl
type ResumeMessage interface{ isResumeMessage() }

type CIFailed struct{ Log CILog }

type CheckpointUnmet struct{ Unmet mission.DoneWhen }

type EngineRestarted struct{}

type SetupFixed struct{ Note mission.Text }

// UsageRestored resumes a player whose Claude account hit its usage limit,
// once an account has usage again.
type UsageRestored struct{}

// RetryUnmet resumes a failed mission the owner sent back to work.
type RetryUnmet struct {
	Note  mission.Text
	Unmet mission.DoneWhen
}

type FailedChecks []CheckName

type CheckName struct{ text string }

type CILog struct{ tail string }

type Input struct {
	State       State
	Lives       mission.Lives
	Deadline    mission.Deadline
	Left        money.USD
	Observation Observation
	Now         time.Time
}

type Decision struct {
	State   State
	Lives   mission.Lives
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

//sumtype:decl
type Observation interface{ isObservation() }

type SlotOpen struct{ Session id.Session }

type SlotsFull struct{}

type PlayerActive struct{}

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

type CheckpointActive struct{}

type CheckpointPassed struct{ Goals mission.Goals }

type CheckpointFailed struct{ Goals mission.Goals }

type PlayerLost struct{}

type CheckpointLost struct{}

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

//sumtype:decl
type State interface{ isState() }

type Queued struct{ Since time.Time }

type Playing struct {
	Session id.Session
	Since   time.Time
}

type WaitingCI struct {
	Session id.Session
	PR      repo.PRNumber
	Head    repo.CommitSHA
}

type Checkpoint struct {
	Session id.Session
	PR      repo.PRNumber
	Head    repo.CommitSHA
}

type Won struct {
	PR   repo.PRNumber
	Head repo.CommitSHA
}

type Failed struct {
	PR    repo.PRNumber
	Unmet mission.DoneWhen
}

type Stuck struct{ Reason StuckReason }

// Resting waits for a Claude account with usage left, then resumes the same session.
type Resting struct {
	Session id.Session
	Until   time.Time
}

// Closed is a mission the owner ended without a win. Its worktree is removed.
type Closed struct{ Note mission.Text }
