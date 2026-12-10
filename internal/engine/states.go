package engine

import (
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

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

func (Queued) isState()     {}
func (Playing) isState()    {}
func (WaitingCI) isState()  {}
func (Checkpoint) isState() {}
func (Won) isState()        {}
func (Failed) isState()     {}
func (Stuck) isState()      {}
