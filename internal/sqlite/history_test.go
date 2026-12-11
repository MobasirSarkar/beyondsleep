package sqlite_test

import (
	"database/sql"
	_ "embed"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

//go:embed testdata/schema_v1.sql
var schemaV1 string

func TestEverySameStateChangeIsRecordedWithItsCause(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "nightly-sync")
	missionID := id.New[id.Mission]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}})
	session := id.New[id.Session]()
	playing := engine.Playing{Session: session, Since: now}
	red := engine.CIRed{Head: mustSHA(t), Checks: engine.FailedChecks{engine.NewCheckName("test (ubuntu)")}, Log: engine.NewCILog("FAIL x_test.go")}
	goals := mission.Goals{{Goal: mustLine(t, "sync runs"), Result: mission.GoalUnmet{}, Evidence: mission.NewEvidence("no log line")}}
	failed := engine.CheckpointFailed{Goals: goals}

	for _, cause := range []engine.Observation{engine.SlotOpen{Session: session}, red, failed} {
		current := store.mission(t, file.Slug)
		store.commit(t, sqlite.Batch{Changes: []sqlite.Change{{Mission: missionID, Expected: current.Version, State: playing, LivesLeft: mustLives(t, 0), Cause: cause, At: now.Add(time.Minute)}}})
	}

	page := events(t, store, sqlite.FromStart{}, 10)
	if len(page.Events) != 4 || len(page.Corrupt) != 0 {
		t.Fatalf("events: got %d (corrupt %v), want 4: queued then three changes", len(page.Events), page.Corrupt)
	}
	if _, queued := page.Events[0].Cause.(sqlite.MissionQueued); !queued {
		t.Errorf("first event cause: got %#v, want MissionQueued", page.Events[0].Cause)
	}
	if got := page.Events[2].Cause; !reflect.DeepEqual(got, sqlite.Observed{Observation: red}) {
		t.Errorf("CI red resume: got %#v, want %#v", got, red)
	}
	if got := page.Events[3].Cause; !reflect.DeepEqual(got, sqlite.Observed{Observation: failed}) {
		t.Errorf("checkpoint verdict: got %#v, want %#v", got, failed)
	}
	if got := page.Events[3].To; !reflect.DeepEqual(got, sqlite.StateWithData{State: playing}) {
		t.Errorf("event state: got %#v, want %#v", got, playing)
	}
	if got := page.Events[3].Lives; !reflect.DeepEqual(got, sqlite.KnownLives{Lives: mustLives(t, 0)}) {
		t.Errorf("event lives: got %#v, want 0", got)
	}

	facts, err := store.Reader.StateFactsSince(t.Context(), now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if before := facts.Facts[1].Before; !reflect.DeepEqual(before, sqlite.KnownLives{Lives: file.Lives}) {
		t.Errorf("lives before the first change: got %#v, want %s", before, file.Lives)
	}
}

func TestEventPagesWalkForwardByID(t *testing.T) {
	store := openStore(t)
	for _, slug := range []string{"a-mission", "b-mission", "c-mission"} {
		store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: id.New[id.Mission](), File: sampleFile(t, slug), At: now}}})
	}
	first := events(t, store, sqlite.FromStart{}, 2)
	if len(first.Events) != 2 || !reflect.DeepEqual(first.State, sqlite.PagePartial{}) {
		t.Fatalf("first page: got %d events, %T; want 2, partial", len(first.Events), first.State)
	}
	if !reflect.DeepEqual(first.Next, sqlite.AfterEvent{Event: first.Events[1].ID}) {
		t.Fatalf("next cursor: got %#v, want the last event", first.Next)
	}
	second := events(t, store, first.Next, 2)
	if len(second.Events) != 1 || !reflect.DeepEqual(second.State, sqlite.PageComplete{}) {
		t.Fatalf("second page: got %d events, %T; want 1, complete", len(second.Events), second.State)
	}
	empty := events(t, store, second.Next, 2)
	if len(empty.Events) != 0 || !reflect.DeepEqual(empty.Next, second.Next) {
		t.Fatalf("past the end: got %d events, cursor %#v; want none and the same cursor", len(empty.Events), empty.Next)
	}
}

func TestACorruptEventIsSkippedAndReported(t *testing.T) {
	store := openStore(t)
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: id.New[id.Mission](), File: sampleFile(t, "bad-row"), At: now}}})
	store.raw(t, `UPDATE events SET cause = 'ci_red', cause_data = '{"head":"not-a-sha"}'`)
	page := events(t, store, sqlite.FromStart{}, 10)
	if len(page.Events) != 0 || len(page.Corrupt) != 1 {
		t.Fatalf("got %d events and %d corrupt, want 0 and 1", len(page.Events), len(page.Corrupt))
	}
	if _, moved := page.Next.(sqlite.AfterEvent); !moved {
		t.Fatalf("the cursor must move past a corrupt row: got %#v", page.Next)
	}
}

func TestPlayerSlotIsKeptFromStartToEnd(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "slot-check")
	missionID := id.New[id.Mission]()
	slot := mustSlot(3)
	store.commit(t, sqlite.Batch{
		NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}},
		RunStarts:   []sqlite.RunStart{{Run: id.New[id.Run](), Mission: missionID, Session: id.New[id.Session](), Kind: sqlite.PlayRun{}, Slot: slot, At: now}},
	})
	open, isOpen := store.mission(t, file.Slug).Run.(sqlite.OpenRun)
	if !isOpen || !reflect.DeepEqual(open.Slot, sqlite.Slot(slot)) {
		t.Fatalf("open run slot: got %#v, want 3", open.Slot)
	}
	store.commit(t, sqlite.Batch{RunEnds: []sqlite.RunEnd{{Mission: missionID, Exit: sqlite.ExitFinished{}, Cost: sqlite.UnknownCost{}, At: now.Add(30 * time.Minute)}}})
	runs, err := store.Reader.RunsSince(t.Context(), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs.Spans) != 1 || !reflect.DeepEqual(runs.Spans[0].Slot, sqlite.Slot(slot)) || !reflect.DeepEqual(runs.Spans[0].Ending, sqlite.EndedAt{At: now.Add(30 * time.Minute)}) {
		t.Fatalf("finished run: got %#v", runs.Spans)
	}
	if _, err := sqlite.ParseSlot(65); err == nil {
		t.Fatal("slot 65 must be rejected")
	}
}

func TestVersionOneDatabaseUpgradesInPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "beyond.db")
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	missionID := id.New[id.Mission]()
	for _, statement := range []string{
		schemaV1,
		"PRAGMA user_version = 1",
		`INSERT INTO events (id, mission_id, at, from_state, to_state) VALUES ('` + id.New[id.Event]().String() + `', '` + missionID.String() + `', '2026-12-01T22:00:00Z', 'new', 'queued')`,
	} {
		if _, err := old.ExecContext(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	page, err := store.Reader.EventsAfter(t.Context(), sqlite.FromStart{}, mustPage(t, 10))
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Events) != 1 || len(page.Corrupt) != 0 {
		t.Fatalf("old event: got %d events, %v corrupt", len(page.Events), page.Corrupt)
	}
	if err := sqlite.ExecForTest(t.Context(), store, "UPDATE events SET cause = 'resume_asked'"); err != nil {
		t.Fatalf("an upgraded database must accept the resume cause: %v", err)
	}
	if err := sqlite.ExecForTest(t.Context(), store, "UPDATE events SET cause = 'done_asked'"); err != nil {
		t.Fatalf("an upgraded database must accept the done cause: %v", err)
	}
	if err := sqlite.ExecForTest(t.Context(), store, "UPDATE events SET cause = 'resume_asked'"); err != nil {
		t.Fatal(err)
	}
	orphan := "INSERT INTO events (id, mission_id, at, from_state, to_state) VALUES ('" + id.New[id.Event]().String() + "', '" + id.New[id.Mission]().String() + "', '2026-12-02T00:00:00Z', 'new', 'queued')"
	for range 8 {
		if err := sqlite.ExecForTest(t.Context(), store, orphan); err == nil {
			t.Fatal("foreign keys must be back on after the upgrade")
		}
	}
	old1 := page.Events[0]
	if !reflect.DeepEqual(old1.Cause, sqlite.Cause(sqlite.UnknownCause{})) || !reflect.DeepEqual(old1.Lives, sqlite.LivesAfter(sqlite.UnknownLives{})) {
		t.Errorf("old event detail: got cause %#v, lives %#v; want unknown", old1.Cause, old1.Lives)
	}
	if _, tagOnly := old1.To.(sqlite.StateTagOnly); !tagOnly {
		t.Errorf("old event state: got %#v, want tag only", old1.To)
	}
}

func events(t *testing.T, store testStore, cursor sqlite.EventCursor, size int) sqlite.EventPage {
	t.Helper()
	page, err := store.Reader.EventsAfter(t.Context(), cursor, mustPage(t, size))
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func mustPage(t *testing.T, size int) sqlite.PageSize {
	t.Helper()
	page, err := sqlite.ParsePageSize(size)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func mustLives(t *testing.T, count int64) mission.Lives {
	t.Helper()
	lives, err := mission.ParseLives(count)
	if err != nil {
		t.Fatal(err)
	}
	return lives
}

func TestReaderRefusesADatabaseItCannotRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "beyond.db")
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{schemaV1, "PRAGMA user_version = 1"} {
		if _, err := old.ExecContext(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	_, _, err = sqlite.OpenReader(t.Context(), path)
	if _, typed := errors.AsType[*sqlite.StoreError](err); !typed || !strings.Contains(err.Error(), "restart beyond serve") {
		t.Fatalf("got %v, want a StoreError asking to restart serve", err)
	}
}
