package sqlite_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func TestAResumeIsRecordedWithItsNote(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "resume-note")
	missionID := id.New[id.Mission]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}})
	note, err := mission.ParseText("installed pkg-config")
	if err != nil {
		t.Fatal(err)
	}
	asked := engine.ResumeAsked{Session: id.New[id.Session](), Note: note}
	current := store.mission(t, file.Slug)
	store.commit(t, sqlite.Batch{Changes: []sqlite.Change{{Mission: missionID, Expected: current.Version, State: engine.Playing{Session: asked.Session, Since: now}, LivesLeft: mustLives(t, 0), Cause: asked, At: now}}})
	page := events(t, store, sqlite.FromStart{}, 10)
	if got := page.Events[len(page.Events)-1].Cause; !reflect.DeepEqual(got, sqlite.Observed{Observation: asked}) {
		t.Fatalf("cause: got %#v, want %#v", got, asked)
	}
}

func TestLastPlaySessionSkipsCheckpoints(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "last-session")
	missionID := id.New[id.Mission]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}})
	if got, _ := store.Reader.LastPlaySession(t.Context(), missionID); got != (sqlite.NoSession{}) {
		t.Fatalf("no runs: got %#v", got)
	}
	play := id.New[id.Session]()
	for index, run := range []struct {
		session id.Session
		kind    sqlite.RunKind
	}{{id.New[id.Session](), sqlite.PlayRun{}}, {play, sqlite.PlayRun{}}, {id.New[id.Session](), sqlite.CheckpointRun{}}} {
		at := now.Add(time.Duration(index) * time.Hour)
		store.commit(t, sqlite.Batch{RunStarts: []sqlite.RunStart{{Run: id.New[id.Run](), Mission: missionID, Session: run.session, Kind: run.kind, Slot: mustSlot(1), At: at}}})
		store.commit(t, sqlite.Batch{RunEnds: []sqlite.RunEnd{{Mission: missionID, Exit: sqlite.ExitFinished{}, Cost: sqlite.UnknownCost{}, At: at.Add(time.Minute)}}})
	}
	got, err := store.Reader.LastPlaySession(t.Context(), missionID)
	if err != nil || got != (sqlite.SessionFound{Session: play}) {
		t.Fatalf("got %#v, %v; want the second play session", got, err)
	}
}
