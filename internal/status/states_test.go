package status_test

import (
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

func TestLaterStatesReachTheBoard(t *testing.T) {
	work := engine.RunningWork{engine.WorkSubagent, engine.WorkCommand}
	cases := map[string]struct {
		state engine.State
		cause engine.Observation
		want  status.State
	}{
		"waiting": {
			engine.Waiting{Session: sessionID, Since: now, Work: work}, engine.PlayerWaiting{Work: work},
			status.State{Name: "waiting", Session: sessionID.String(), Since: now.UTC().Format("2006-01-02T15:04:05Z07:00"), Note: "1 subagent, 1 command"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			in := seed(t)
			file := sampleFileNamed(t, "older-work")
			commit(t, in.store, sqlite.Batch{Changes: []sqlite.Change{{Mission: other, Expected: version(t, in.store, file.Slug), State: tc.state, Cause: tc.cause, At: now}}})
			snapshot := build(t, in)
			for _, found := range snapshot.Missions {
				if found.Slug == "older-work" && found.State != tc.want {
					t.Errorf("got %+v, want %+v", found.State, tc.want)
				}
			}
			if len(snapshot.Missions) != 2 || len(snapshot.Corrupt) != 0 {
				t.Errorf("%d missions, corrupt %v", len(snapshot.Missions), snapshot.Corrupt)
			}
		})
	}
}
