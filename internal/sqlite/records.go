package sqlite

import (
	"fmt"
)

func (NoOpenRun) isRun() {}
func (OpenRun) isRun()   {}

func (PlayerSlot) isSlot() {}
func (NoSlot) isSlot()     {}

func ParseSlot(number int64) (PlayerSlot, error) {
	if number < 1 || number > maxSlot {
		return PlayerSlot{}, &StoreError{Operation: "player slot", Err: fmt.Errorf("must be 1 to %d, got %d", maxSlot, number)}
	}
	return PlayerSlot{number: number}, nil
}

func (s PlayerSlot) Int64() int64 {
	return s.number
}

func (PlayRun) isRunKind()       {}
func (CheckpointRun) isRunKind() {}

func (ExitFinished) isRunExit()    {}
func (ExitCrashed) isRunExit()     {}
func (ExitBudgetSpent) isRunExit() {}
func (ExitStopped) isRunExit()     {}

func (KnownCost) isCost()   {}
func (UnknownCost) isCost() {}
