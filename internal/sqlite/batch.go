package sqlite

import (
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
)

type Batch struct {
	NewMissions []NewMission
	Changes     []Change
	RunStarts   []RunStart
	RunEnds     []RunEnd
	BugReports  []BugReport
}

type NewMission struct {
	ID   id.Mission
	File mission.File
	At   time.Time
}

type Change struct {
	Mission   id.Mission
	Expected  Version
	State     engine.State
	LivesLeft mission.Lives
	Cause     engine.Observation
	At        time.Time
}

type RunStart struct {
	Run     id.Run
	Mission id.Mission
	Session id.Session
	Kind    RunKind
	Slot    PlayerSlot
	At      time.Time
}

type RunEnd struct {
	Mission id.Mission
	Exit    RunExit
	Cost    Cost
	At      time.Time
}

type BugReport struct {
	ID      id.Request
	Mission id.Mission
	Run     id.Run
	Body    mission.Text
	At      time.Time
}
