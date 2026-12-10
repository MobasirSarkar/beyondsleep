package sqlite

import (
	"fmt"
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
	Slot    Slot
	Started time.Time
}

func (NoOpenRun) isRun() {}
func (OpenRun) isRun()   {}

//sumtype:decl
type Slot interface{ isSlot() }

type PlayerSlot struct{ number int64 }

type NoSlot struct{}

func (PlayerSlot) isSlot() {}
func (NoSlot) isSlot()     {}

const maxSlot = 64

func ParseSlot(number int64) (PlayerSlot, error) {
	if number < 1 || number > maxSlot {
		return PlayerSlot{}, &StoreError{Operation: "player slot", Err: fmt.Errorf("must be 1 to %d, got %d", maxSlot, number)}
	}
	return PlayerSlot{number: number}, nil
}

func (s PlayerSlot) Int64() int64 {
	return s.number
}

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
