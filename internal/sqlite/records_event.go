package sqlite

import (
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
)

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

func (t StateTag) String() string {
	return t.name
}

//sumtype:decl
type EventState interface{ isEventState() }

type StateWithData struct{ State engine.State }

type StateTagOnly struct{ Tag StateTag }

func (StateWithData) isEventState() {}
func (StateTagOnly) isEventState()  {}

//sumtype:decl
type LivesAfter interface{ isLivesAfter() }

type KnownLives struct{ Lives mission.Lives }

type UnknownLives struct{}

func (KnownLives) isLivesAfter()   {}
func (UnknownLives) isLivesAfter() {}

//sumtype:decl
type Cause interface{ isCause() }

type Observed struct{ Observation engine.Observation }

type MissionQueued struct{}

type UnknownCause struct{}

func (Observed) isCause()      {}
func (MissionQueued) isCause() {}
func (UnknownCause) isCause()  {}
