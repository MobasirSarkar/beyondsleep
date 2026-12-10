package engine

import (
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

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

func (StartPlayer) isAction()     {}
func (ResumePlayer) isAction()    {}
func (StopPlayer) isAction()      {}
func (StartCheckpoint) isAction() {}
func (StopCheckpoint) isAction()  {}

//sumtype:decl
type ResumeMessage interface{ isResumeMessage() }

type CIFailed struct{ Log CILog }

type CheckpointUnmet struct{ Unmet mission.DoneWhen }

type EngineRestarted struct{}

func (CIFailed) isResumeMessage()        {}
func (CheckpointUnmet) isResumeMessage() {}
func (EngineRestarted) isResumeMessage() {}
