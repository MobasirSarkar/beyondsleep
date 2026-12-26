package sqlite_test

import (
	"context"
	"errors"
	"github.com/MobasirSarkar/beyondsleep/internal/account"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

var now = time.Date(2026, 12, 10, 23, 0, 0, 0, time.UTC)

type testStore struct {
	*sqlite.Store
	path string
	stop func()
}

var slotOne = mustSlot(1)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

func TestDatabaseFileIsPrivate(t *testing.T) {
	path := openStore(t).path
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("database mode: got %o, want 600", mode)
	}
}

func TestOpenRejectsUnsafePaths(t *testing.T) {
	for _, path := range []string{"relative.db", "/tmp/a?mode=memory", "/tmp/a#b"} {
		_, err := sqlite.Open(t.Context(), path)
		if _, typed := errors.AsType[*sqlite.StoreError](err); !typed {
			t.Errorf("%q: got %v, want *sqlite.StoreError", path, err)
		}
	}
}

func TestNewMissionRoundTrips(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "daily-digest")
	file.After = []mission.Slug{sampleFile(t, "schema-change").Slug, sampleFile(t, "mailer-setup").Slug}
	missionID := id.New[id.Mission]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}})

	found, err := store.Reader.MissionBySlug(t.Context(), file.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if found.ID != missionID {
		t.Fatalf("id: got %s, want %s", found.ID, missionID)
	}
	if !reflect.DeepEqual(found.File, file) {
		t.Fatalf("file:\n got %#v\nwant %#v", found.File, file)
	}
	if !reflect.DeepEqual(found.State, engine.State(engine.Queued{Since: now})) {
		t.Fatalf("state: got %#v, want Queued", found.State)
	}
	if _, noRun := found.Run.(sqlite.NoOpenRun); !noRun {
		t.Fatalf("run: got %#v, want NoOpenRun", found.Run)
	}
}

func TestEveryStateRoundTrips(t *testing.T) {
	session := id.New[id.Session]()
	pr := mustPR(t, 12)
	head := mustSHA(t)
	states := []engine.State{
		engine.Queued{Since: now},
		engine.Playing{Session: session, Since: now},
		engine.Waiting{Session: session, Since: now, Work: engine.RunningWork{engine.WorkSubagent, engine.WorkMonitor}},
		engine.WaitingCI{Session: session, PR: pr, Head: head},
		engine.Won{PR: pr, Head: head},
		engine.Stuck{Reason: engine.StuckNoPullRequest{}},
		engine.Stuck{Reason: engine.StuckCrashed{}},
		engine.Stuck{Reason: engine.StuckBudgetSpent{}},
		engine.Stuck{Reason: engine.StuckBugReported{Request: id.New[id.Request]()}},
		engine.Stuck{Reason: engine.StuckDeadline{At: now}},
		engine.Stuck{Reason: engine.StuckStillRed{Head: head}},
		engine.Resting{Session: session, Until: now.Add(time.Hour)},
		engine.Closed{Note: mustText(t, "finished by hand")},
	}
	store := openStore(t)
	file := sampleFile(t, "round-trip")
	missionID := id.New[id.Mission]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}})

	for _, state := range states {
		current := store.mission(t, file.Slug)
		store.commit(t, sqlite.Batch{Changes: []sqlite.Change{{Mission: missionID, Expected: current.Version, State: state, Cause: engine.SlotOpen{Session: id.New[id.Session]()}, At: now}}})
		if got := store.mission(t, file.Slug).State; !reflect.DeepEqual(got, state) {
			t.Errorf("got %#v, want %#v", got, state)
		}
	}
}

func TestStaleVersionIsRejected(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "stale")
	missionID := id.New[id.Mission]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}})
	stale := store.mission(t, file.Slug).Version

	playing := engine.Playing{Session: id.New[id.Session](), Since: now}
	store.commit(t, sqlite.Batch{Changes: []sqlite.Change{{Mission: missionID, Expected: stale, State: playing, Cause: engine.SlotOpen{Session: id.New[id.Session]()}, At: now}}})
	err := store.Writer.Commit(t.Context(), sqlite.Batch{Changes: []sqlite.Change{{Mission: missionID, Expected: stale, State: engine.Queued{Since: now}, Cause: engine.SlotOpen{Session: id.New[id.Session]()}, At: now}}})
	if _, typed := errors.AsType[*sqlite.VersionConflictError](err); !typed {
		t.Fatalf("got %v, want *sqlite.VersionConflictError", err)
	}
	if got := store.mission(t, file.Slug).State; !reflect.DeepEqual(got, engine.State(playing)) {
		t.Fatalf("state after conflict: got %#v, want the newer Playing", got)
	}
}

func TestOneOpenRunPerMission(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "runs")
	missionID := id.New[id.Mission]()
	session := id.New[id.Session]()
	start := func() sqlite.RunStart {
		return sqlite.RunStart{Run: id.New[id.Run](), Mission: missionID, Session: session, Kind: sqlite.PlayRun{}, Slot: slotOne, At: now}
	}
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}, RunStarts: []sqlite.RunStart{start()}})

	err := store.Writer.Commit(t.Context(), sqlite.Batch{RunStarts: []sqlite.RunStart{start()}})
	if _, typed := errors.AsType[*sqlite.StoreError](err); !typed {
		t.Fatalf("second open run: got %v, want *sqlite.StoreError", err)
	}
	open, isOpen := store.mission(t, file.Slug).Run.(sqlite.OpenRun)
	if !isOpen || open.Session != session {
		t.Fatalf("run: got %#v, want the first open run", store.mission(t, file.Slug).Run)
	}

	cost, err := money.FromCents(42)
	if err != nil {
		t.Fatal(err)
	}
	store.commit(t, sqlite.Batch{
		RunEnds:   []sqlite.RunEnd{{Mission: missionID, Exit: sqlite.ExitFinished{}, Cost: sqlite.KnownCost{USD: cost}, At: now}},
		RunStarts: []sqlite.RunStart{start()},
	})
	if _, isOpen := store.mission(t, file.Slug).Run.(sqlite.OpenRun); !isOpen {
		t.Fatal("ending and starting a run in one batch should leave one open run")
	}
}

func TestFailingBatchDoesNotUndoItsNeighbours(t *testing.T) {
	store := openStore(t)
	good := sampleFile(t, "good")
	missionID := id.New[id.Mission]()
	duplicateID := id.New[id.Mission]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: duplicateID, File: sampleFile(t, "taken"), At: now}}})

	var group sync.WaitGroup
	results := make([]error, 2)
	group.Go(func() {
		results[0] = store.Writer.Commit(t.Context(), sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: id.New[id.Mission](), File: sampleFile(t, "taken"), At: now}}})
	})
	group.Go(func() {
		results[1] = store.Writer.Commit(t.Context(), sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: good, At: now}}})
	})
	group.Wait()

	if results[0] == nil {
		t.Fatal("duplicate slug: want an error")
	}
	if results[1] != nil {
		t.Fatalf("good batch: %v", results[1])
	}
	if found := store.mission(t, good.Slug); found.ID != missionID {
		t.Fatalf("good mission missing after a neighbour failed")
	}
}

func TestCorruptRowIsReported(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "corrupt")
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: id.New[id.Mission](), File: file, At: now}}})
	store.raw(t, "UPDATE missions SET state_data = '{\"since\":\"yesterday\"}'")

	_, err := store.Reader.MissionBySlug(t.Context(), file.Slug)
	if _, typed := errors.AsType[*sqlite.CorruptRowError](err); !typed {
		t.Fatalf("got %v, want *sqlite.CorruptRowError", err)
	}
}

func TestActiveMissionsSkipsFinishedOnes(t *testing.T) {
	store := openStore(t)
	active := sampleFile(t, "active")
	done := sampleFile(t, "done")
	doneID := id.New[id.Mission]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{
		{ID: id.New[id.Mission](), File: active, At: now},
		{ID: doneID, File: done, At: now},
	}})
	version := store.mission(t, done.Slug).Version
	won := engine.Won{PR: mustPR(t, 3), Head: mustSHA(t)}
	store.commit(t, sqlite.Batch{Changes: []sqlite.Change{{Mission: doneID, Expected: version, State: won, Cause: engine.SlotOpen{Session: id.New[id.Session]()}, At: now}}})

	list, err := store.Reader.ActiveMissions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Missions) != 1 || list.Missions[0].File.Slug != active.Slug {
		t.Fatalf("got %d active missions, want only %s", len(list.Missions), active.Slug)
	}
}

func TestOneCorruptMissionDoesNotHideTheOthers(t *testing.T) {
	store := openStore(t)
	broken, healthy := sampleFile(t, "broken"), sampleFile(t, "healthy")
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{
		{ID: id.New[id.Mission](), File: broken, At: now},
		{ID: id.New[id.Mission](), File: healthy, At: now},
	}})
	store.raw(t, "UPDATE missions SET state_data = '{\"since\":\"yesterday\"}' WHERE slug = 'broken'")

	list, err := store.Reader.ActiveMissions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Missions) != 1 || list.Missions[0].File.Slug != healthy.Slug || len(list.Corrupt) != 1 {
		t.Fatalf("got %d missions and %d corrupt, want the healthy one and one corrupt", len(list.Missions), len(list.Corrupt))
	}
}

func TestOneBugReportPerRun(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "spam")
	missionID, run := id.New[id.Mission](), id.New[id.Run]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}})
	body, _ := mission.ParseText("gh is logged out")
	var reports []sqlite.BugReport
	for range 50 {
		reports = append(reports, sqlite.BugReport{ID: id.New[id.Request](), Mission: missionID, Run: run, Body: body, At: now})
	}
	store.commit(t, sqlite.Batch{BugReports: reports})
	store.commit(t, sqlite.Batch{BugReports: reports[:1]})

	found, err := store.Reader.BugReportForRun(t.Context(), run)
	if err != nil {
		t.Fatal(err)
	}
	first, isFound := found.(sqlite.BugReportFound)
	if !isFound || first.ID != reports[0].ID {
		t.Fatalf("got %#v, want the first report only", found)
	}
}

func TestReaderNeverCreatesTheDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "beyond.db")
	if _, _, err := sqlite.OpenReader(t.Context(), path); err == nil {
		t.Fatal("want an error for a missing database")
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the reader created %s", path)
	}
}

func TestOpenRestrictsALooseDatabase(t *testing.T) {
	store := openStore(t)
	store.stop()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.WriteFile(store.path+suffix, nil, 0o600); err != nil && suffix != "" {
			t.Fatal(err)
		}
		if err := os.Chmod(store.path+suffix, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := sqlite.Open(t.Context(), store.path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reopened.Close() }()
	for _, suffix := range []string{"", "-wal", "-shm"} {
		info, err := os.Stat(store.path + suffix)
		if err == nil && info.Mode().Perm() != 0o600 {
			t.Errorf("%s is %o, want 600", suffix, info.Mode().Perm())
		}
	}
}

func TestCommitAfterShutdownFailsInsteadOfHanging(t *testing.T) {
	store := openStore(t)
	store.stop()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	err := store.Writer.Commit(ctx, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: id.New[id.Mission](), File: sampleFile(t, "late"), At: now}}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want context.DeadlineExceeded", err)
	}
}

func openStore(t *testing.T) testStore {
	t.Helper()
	return openStoreAt(t, filepath.Join(t.TempDir(), "beyond.db"))
}

func openStoreAt(t *testing.T, path string) testStore {
	t.Helper()
	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var running sync.WaitGroup
	running.Go(func() {
		if err := store.Writer.Run(ctx); err != nil {
			t.Errorf("writer: %v", err)
		}
	})
	var once sync.Once
	stop := func() { once.Do(func() { cancel(); running.Wait() }) }
	t.Cleanup(func() {
		stop()
		if err := store.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return testStore{Store: store, path: path, stop: stop}
}

func (s testStore) commit(t *testing.T, batch sqlite.Batch) {
	t.Helper()
	if err := s.Writer.Commit(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
}

func (s testStore) mission(t *testing.T, slug mission.Slug) sqlite.Mission {
	t.Helper()
	found, err := s.Reader.MissionBySlug(t.Context(), slug)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func (s testStore) raw(t *testing.T, statement string) {
	t.Helper()
	if err := sqlite.ExecForTest(t.Context(), s.Store, statement); err != nil {
		t.Fatal(err)
	}
}

func sampleFile(t *testing.T, slug string) mission.File {
	t.Helper()
	zone, err := clock.ParseZone("UTC")
	if err != nil {
		t.Fatal(err)
	}
	by, _ := clock.ParseTimeOfDay("07:00")
	budget, _ := money.ParseUSD("20")
	parsedSlug, err := mission.ParseSlug(slug)
	if err != nil {
		t.Fatal(err)
	}
	file, err := mission.Parse(mission.ParseRequest{
		Raw:      []byte("---\nrepo: api\nbase: develop\n---\n# Digest\n## Why\nThe team asked.\n## Done when\n- a digest is sent\n- CI is green\n## Context\nUse Oban.\n## Notes\nShort.\n"),
		Slug:     parsedSlug,
		Defaults: mission.Defaults{By: by, Budget: budget, Pace: mission.UseTheTime{}},
		Now:      now,
		Zone:     zone,
	})
	if err != nil {
		t.Fatal(err)
	}
	boss, err := mission.ParseBossID("prod-tag")
	if err != nil {
		t.Fatal(err)
	}
	file.Bosses = []mission.BossID{boss}
	return file
}

func mustPR(t *testing.T, raw int64) repo.PRNumber {
	t.Helper()
	pr, err := repo.ParsePRNumber(raw)
	if err != nil {
		t.Fatal(err)
	}
	return pr
}

func mustSHA(t *testing.T) repo.CommitSHA {
	t.Helper()
	sha, err := repo.ParseCommitSHA(strings.Repeat("c", 40))
	if err != nil {
		t.Fatal(err)
	}
	return sha
}

func TestOneGroupIsOneTransactionWithAtomicBatches(t *testing.T) {
	store := openStore(t)
	good := sampleFile(t, "grouped")
	missionID := id.New[id.Mission]()
	missing := id.New[id.Mission]()
	results, err := sqlite.ApplyGroupForTest(t.Context(), store.Store, []sqlite.Batch{
		{NewMissions: []sqlite.NewMission{{ID: missionID, File: good, At: now}}},
		{Changes: []sqlite.Change{{Mission: missing, State: engine.Queued{Since: now}, Cause: engine.SlotOpen{Session: id.New[id.Session]()}, At: now}}},
	})
	if err != nil {
		t.Fatalf("group: %v", err)
	}
	if results[0] != nil {
		t.Fatalf("good batch: %v", results[0])
	}
	if results[1] == nil {
		t.Fatal("change on a missing mission: want an error")
	}
	if found := store.mission(t, good.Slug); found.ID != missionID {
		t.Fatal("the good batch was undone by its failing neighbour")
	}
}

func mustSlot(number int64) sqlite.PlayerSlot {
	slot, err := sqlite.ParseSlot(number)
	if err != nil {
		panic(err)
	}
	return slot
}

func mustText(t *testing.T, raw string) mission.Text {
	t.Helper()
	text, err := mission.ParseText(raw)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestNewCausesRoundTripInHistory(t *testing.T) {
	store := openStore(t)
	file := sampleFile(t, "causes")
	missionID := id.New[id.Mission]()
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}})
	causes := []engine.Observation{
		engine.PlayerExited{Outcome: engine.UsageLimited{Until: now.Add(time.Hour)}, PullRequest: engine.NoPullRequest{}},
		engine.PlayerWaiting{Work: engine.RunningWork{engine.WorkCommand, engine.WorkTimer}},
		engine.StillResting{},
		engine.RestOver{},
		engine.CloseAsked{Note: mustText(t, "dropped")},
		engine.ParentOpen{},
		engine.ParentMerged{Parent: sampleFile(t, "first").Slug, Head: mustSHA(t), Onto: mustBranch(t, "main")},
	}
	for _, cause := range causes {
		current := store.mission(t, file.Slug)
		store.commit(t, sqlite.Batch{Changes: []sqlite.Change{{Mission: missionID, Expected: current.Version, State: engine.Closed{}, Cause: cause, At: now}}})
	}
	page := events(t, store, sqlite.FromStart{}, 10)
	if len(page.Events) != len(causes)+1 || len(page.Corrupt) != 0 {
		t.Fatalf("got %d events, corrupt %v", len(page.Events), page.Corrupt)
	}
	for index, cause := range causes {
		if got := page.Events[index+1].Cause; !reflect.DeepEqual(got, sqlite.Observed{Observation: cause}) {
			t.Errorf("got %#v, want %#v", got, cause)
		}
	}
}

func TestRestsKeepTheLaterEndAndDeadlinesMove(t *testing.T) {
	store := openStore(t)
	selected, err := account.ParseID("41e5dad1-af99-4f5e-b97a-4a8d77e70307")
	if err != nil {
		t.Fatal(err)
	}
	store.commit(t, sqlite.Batch{Rests: []account.Rest{{Account: selected, Until: now.Add(2 * time.Hour)}}})
	store.commit(t, sqlite.Batch{Rests: []account.Rest{{Account: selected, Until: now.Add(time.Hour)}}})
	rests, err := store.Reader.AccountRests(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := rests[selected]; !got.Equal(now.Add(2 * time.Hour)) {
		t.Errorf("rest until %v, want the later end", got)
	}
	file := sampleFile(t, "late")
	missionID := id.New[id.Mission]()
	later := mission.NewDeadline(now.Add(48 * time.Hour))
	store.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now}}})
	store.commit(t, sqlite.Batch{Deadlines: []sqlite.NewDeadline{{Mission: missionID, Deadline: later}}})
	if got := store.mission(t, file.Slug).File.Deadline.Time(); !got.Equal(later.Time()) {
		t.Errorf("deadline %v, want %v", got, later.Time())
	}
}

func mustBranch(t *testing.T, raw string) repo.Branch {
	t.Helper()
	branch, err := repo.ParseBranch(raw)
	if err != nil {
		t.Fatal(err)
	}
	return branch
}
