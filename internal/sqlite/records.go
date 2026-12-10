package sqlite

import (
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/money"
)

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
	Started time.Time
}

func (NoOpenRun) isRun() {}
func (OpenRun) isRun()   {}

//sumtype:decl
type RunKind interface{ isRunKind() }

type PlayRun struct{}

type CheckpointRun struct{}

func (PlayRun) isRunKind()       {}
func (CheckpointRun) isRunKind() {}

//sumtype:decl
type RunExit interface{ isRunExit() }

type ExitFinished struct{}

type ExitCrashed struct{}

type ExitBudgetSpent struct{}

type ExitStopped struct{}

func (ExitFinished) isRunExit()    {}
func (ExitCrashed) isRunExit()     {}
func (ExitBudgetSpent) isRunExit() {}
func (ExitStopped) isRunExit()     {}

//sumtype:decl
type Cost interface{ isCost() }

type KnownCost struct{ USD money.USD }

type UnknownCost struct{}

func (KnownCost) isCost()   {}
func (UnknownCost) isCost() {}
