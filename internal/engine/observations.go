package engine

import (
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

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

func (SlotOpen) isObservation()         {}
func (SlotsFull) isObservation()        {}
func (PlayerActive) isObservation()     {}
func (PlayerExited) isObservation()     {}
func (CIPending) isObservation()        {}
func (CIRed) isObservation()            {}
func (CIGreen) isObservation()          {}
func (CheckpointActive) isObservation() {}
func (CheckpointPassed) isObservation() {}
func (CheckpointFailed) isObservation() {}
func (PlayerLost) isObservation()       {}
func (CheckpointLost) isObservation()   {}

//sumtype:decl
type Outcome interface{ isOutcome() }

type Finished struct{}

type Crashed struct{}

type BudgetSpent struct{}

type BugReported struct{ Request id.Request }

func (Finished) isOutcome()    {}
func (Crashed) isOutcome()     {}
func (BudgetSpent) isOutcome() {}
func (BugReported) isOutcome() {}

//sumtype:decl
type PullRequest interface{ isPullRequest() }

type PullRequestOpened struct {
	PR   repo.PRNumber
	Head repo.CommitSHA
}

type NoPullRequest struct{}

func (PullRequestOpened) isPullRequest() {}
func (NoPullRequest) isPullRequest()     {}
