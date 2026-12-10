package engine

import (
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/id"
)

//sumtype:decl
type StuckReason interface{ isStuckReason() }

type StuckNoPullRequest struct{}

type StuckCrashed struct{}

type StuckBudgetSpent struct{}

type StuckBugReported struct{ Request id.Request }

type StuckDeadline struct{ At time.Time }

func (StuckNoPullRequest) isStuckReason() {}
func (StuckCrashed) isStuckReason()       {}
func (StuckBudgetSpent) isStuckReason()   {}
func (StuckBugReported) isStuckReason()   {}
func (StuckDeadline) isStuckReason()      {}
