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

//go:embed testdata/schema_v8.sql
var schemaV8 string

func TestEverySameStateChangeIsRecordedWithItsCause(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "nightly-sync")
	missionID := id.New[id.Mission]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}})
	session := id.New[id.Session]()
	playing := engine.Playing{Session: session, Since: now}
	red := engine.CIRed{Head: mustSHA(t), Checks: engine.FailedChecks{engine.NewCheckName("test (ubuntu)")}, Log: engine.NewCILog("FAIL x_test.go")}
	green := engine.CIGreen{Head: mustSHA(t)}

	for _, cause := range []engine.Observation{engine.SlotOpen{Session: session}, red, green} {
		current := store.mission(t, file.Slug)
		store.commit(t, sqlite.Batch{Changes: []sqlite.Change{{Mission: missionID, Expected: current.Version, State: playing, Cause: cause, At: now.Add(time.Minute)}}})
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
	if got := page.Events[3].Cause; !reflect.DeepEqual(got, sqlite.Observed{Observation: green}) {
		t.Errorf("CI green: got %#v, want %#v", got, green)
	}
	if got := page.Events[3].To; !reflect.DeepEqual(got, sqlite.StateWithData{State: playing}) {
		t.Errorf("event state: got %#v, want %#v", got, playing)
	}
}

func TestOldCheckpointEventsStayReadable(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "old-checkpoint")
	missionID := id.New[id.Mission]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}})
	insert := `INSERT INTO events (id, mission_id, at, from_state, to_state, lives_left, state_data, cause, cause_data) VALUES ('` +
		id.New[id.Event]().String() + `', '` + missionID.String() + `', '2026-12-11T02:30:00Z', 'checkpoint', 'failed', 0,
		'{"pr":7,"unmet":["sync runs"]}', 'checkpoint_failed', '{"goals":[{"goal":"sync runs","result":"unmet","evidence":"no log line"}]}')`
	if err := sqlite.ExecForTest(t.Context(), store.Store, insert); err != nil {
		t.Fatal(err)
	}
	page := events(t, store, sqlite.FromStart{}, 10)
	if len(page.Events) != 2 || len(page.Corrupt) != 0 {
		t.Fatalf("events: got %d (corrupt %v), want 2", len(page.Events), page.Corrupt)
	}
	old := page.Events[1]
	verdict, isPast := old.Cause.(sqlite.PastCheckpoint)
	if !isPast || verdict.Kind.String() != "checkpoint_failed" || len(verdict.Goals) != 1 || verdict.Goals[0].Evidence.String() != "no log line" {
		t.Errorf("old verdict: got %#v, want a past checkpoint with its goal", old.Cause)
	}
	if _, isGoalUnmet := verdict.Goals[0].Result.(mission.GoalUnmet); !isGoalUnmet {
		t.Errorf("old goal result: got %#v, want unmet", verdict.Goals[0].Result)
	}
	if _, tagOnly := old.To.(sqlite.StateTagOnly); !tagOnly {
		t.Errorf("old failed state: got %#v, want tag only", old.To)
	}
}

func TestCheckpointAndFailedMissionsUpgradeWithoutLoss(t *testing.T) {
	path := filepath.Join(t.TempDir(), "beyond.db")
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	checking, failed := id.New[id.Mission](), id.New[id.Mission]()
	row := func(missionID id.Mission, slug, state, data string) string {
		return `INSERT INTO missions VALUES ('` + missionID.String() + `', '` + slug + `', 'api', 'repo:', 'T', 'w', '["d"]', '', '', '2026-12-11T07:00:00Z', '20.00', 'use the time', '[]', 2, 1, '` + state + `', '` + data + `', 3, '2026-12-11T00:00:00Z', '2026-12-11T01:00:00Z')`
	}
	session := id.New[id.Session]().String()
	head := mustSHA(t).String()
	for _, statement := range []string{
		schemaV1,
		"PRAGMA user_version = 1",
		row(checking, "checking", "checkpoint", `{"session":"`+session+`","pr":7,"head":"`+head+`"}`),
		row(failed, "failed", "failed", `{"pr":8,"unmet":["d"]}`),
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
	upgraded := testStore{Store: store}
	parsed, err := id.Parse[id.Session](session)
	if err != nil {
		t.Fatal(err)
	}
	want := engine.WaitingCI{Session: parsed, PR: mustPR(t, 7), Head: mustSHA(t)}
	if got := upgraded.mission(t, sampleFile(t, "checking").Slug).State; !reflect.DeepEqual(got, engine.State(want)) {
		t.Errorf("a mission in its final check: got %#v, want it back waiting for CI", got)
	}
	ended := upgraded.mission(t, sampleFile(t, "failed").Slug).State
	if closed, isClosed := ended.(engine.Closed); !isClosed || !strings.Contains(closed.Note.String(), "checkpoint") {
		t.Errorf("a failed mission: got %#v, want closed with a note", ended)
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
	move := "INSERT INTO branch_moves (id, repo, branch, at, cause, from_commit, to_commit, pr) VALUES ('" + id.New[id.Event]().String() + "', 'api', 'main', '2026-12-22T00:00:00Z', 'found', '', '" + strings.Repeat("a", 40) + "', 0)"
	if err := sqlite.ExecForTest(t.Context(), store, move); err != nil {
		t.Fatalf("an upgraded database must hold branch moves: %v", err)
	}
	orphan := "INSERT INTO events (id, mission_id, at, from_state, to_state) VALUES ('" + id.New[id.Event]().String() + "', '" + id.New[id.Mission]().String() + "', '2026-12-02T00:00:00Z', 'new', 'queued')"
	for range 8 {
		if err := sqlite.ExecForTest(t.Context(), store, orphan); err == nil {
			t.Fatal("foreign keys must be back on after the upgrade")
		}
	}
	old1 := page.Events[0]
	if !reflect.DeepEqual(old1.Cause, sqlite.Cause(sqlite.UnknownCause{})) {
		t.Errorf("old event detail: got cause %#v; want unknown", old1.Cause)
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

func TestVersionEightDatabaseUpgradesWithEveryRowUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "beyond.db")
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	missionID, session := id.New[id.Mission](), id.New[id.Session]()
	for _, statement := range []string{
		schemaV8,
		"PRAGMA user_version = 8",
		`INSERT INTO missions VALUES ('` + missionID.String() + `', 'digest', 'api', 'repo:', 'T', 'w', '["d"]', '', '', '2026-12-11T07:00:00Z', '20.00', 'use the time', '[]', '["first"]', 'playing', '{"session":"` + session.String() + `","since":"2026-12-11T01:00:00Z"}', 3, '2026-12-11T00:00:00Z', '2026-12-11T01:00:00Z')`,
		`INSERT INTO open_runs VALUES ('` + missionID.String() + `', '` + id.New[id.Run]().String() + `', '` + session.String() + `', 'play', '2026-12-11T01:00:00Z', 1)`,
		`INSERT INTO events VALUES ('` + id.New[id.Event]().String() + `', '` + missionID.String() + `', '2026-12-11T01:00:00Z', 'queued', 'playing', 2, '{}', 'slot_open', '{"session":"` + session.String() + `"}')`,
	} {
		if _, err := old.ExecContext(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	before := dump(t, old)
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	store := openStoreAt(t, path)
	reopened, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	if after := dump(t, reopened); before != after {
		t.Errorf("rows changed in the upgrade:\nbefore %s\nafter  %s", before, after)
	}

	current := store.mission(t, sampleFile(t, "digest").Slug)
	if _, open := current.Run.(sqlite.OpenRun); !open {
		t.Errorf("the open run is lost: %#v", current.Run)
	}
	want := engine.Waiting{Session: session, Since: now, Work: engine.RunningWork{engine.WorkSubagent}}
	store.commit(t, sqlite.Batch{Changes: []sqlite.Change{{Mission: missionID, Expected: current.Version, State: want, Cause: engine.PlayerWaiting{Work: want.Work}, At: now}}})
	list, err := store.Reader.ActiveMissions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Missions) != 1 || !reflect.DeepEqual(list.Missions[0].State, engine.State(want)) {
		t.Errorf("a waiting mission stays active: got %#v", list.Missions)
	}
}

func TestRunStartsGoBackToTheOwnersLastResume(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "starts")
	missionID, session := id.New[id.Mission](), id.New[id.Session]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}})
	at := now
	change := func(state engine.State, cause engine.Observation) {
		t.Helper()
		at = at.Add(time.Minute)
		store.commit(t, sqlite.Batch{Changes: []sqlite.Change{{Mission: missionID, Expected: store.mission(t, file.Slug).Version, State: state, Cause: cause, At: at}}})
	}
	starts := func() engine.RunStarts {
		t.Helper()
		found, err := store.Reader.RunStarts(t.Context(), missionID)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	playing := func() engine.Playing { return engine.Playing{Session: session, Since: at} }
	work := engine.RunningWork{engine.WorkCommand}
	ended := engine.PlayerExited{Outcome: engine.Finished{}, PullRequest: engine.NoPullRequest{}}

	change(playing(), engine.SlotOpen{Session: session})
	change(engine.Waiting{Session: session, Since: at, Work: work}, engine.PlayerWaiting{Work: work})
	change(playing(), engine.PlayerActive{})
	change(playing(), ended)
	want := engine.RunStarts{{At: at, Cause: ended}, {At: at.Add(-3 * time.Minute), Cause: engine.SlotOpen{Session: session}}}
	if got := starts(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v\nwant %#v: waking is no start", got, want)
	}
	change(engine.Stuck{Reason: engine.StuckNoPullRequest{}}, ended)
	change(playing(), engine.ResumeAsked{Session: session, Note: mustText(t, "go on")})
	if got := starts(); len(got) != 0 {
		t.Errorf("got %#v; the owner's resume starts the count again", got)
	}
	change(playing(), engine.PlayerLost{})
	if got := starts(); len(got) != 1 || got[0].Cause != (engine.PlayerLost{}) {
		t.Errorf("got %#v, want the one start since the resume", got)
	}
}

func dump(t *testing.T, db *sql.DB) string {
	t.Helper()
	var all strings.Builder
	for _, query := range []string{
		"SELECT json_array(id, slug, repo, base, title, why, done_when, context, extra, deadline, budget, pace, bosses, after_missions, state, state_data, version, created_at, updated_at) FROM missions ORDER BY id",
		"SELECT json_array(id, mission_id, at, from_state, to_state, lives_left, state_data, cause, cause_data) FROM events ORDER BY id",
		"SELECT json_array(mission_id, run_id, session_id, kind, started_at, slot) FROM open_runs ORDER BY run_id",
	} {
		rows, err := db.QueryContext(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var row string
			if err := rows.Scan(&row); err != nil {
				t.Fatal(err)
			}
			all.WriteString(row + "\n")
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Fatal(err)
		}
	}
	return all.String()
}
