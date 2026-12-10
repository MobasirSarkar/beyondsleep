package status_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/clock"
	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/leakcheck"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/money"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

var update = flag.Bool("update", false, "rewrite the golden snapshot")

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

var (
	now        = time.Date(2026, 12, 10, 20, 0, 0, 0, time.UTC)
	missionID  = mustID[id.Mission]("019b0a00-0000-7000-8000-000000000001")
	sessionID  = mustID[id.Session]("019b0a00-0000-7000-8000-000000000002")
	runID      = mustID[id.Run]("019b0a00-0000-7000-8000-000000000003")
	other      = mustID[id.Mission]("019b0a00-0000-7000-8000-000000000004")
	eventIDs   = regexp.MustCompile(`"(id|next)":"[0-9a-f-]{36}"`)
	missionIDs = regexp.MustCompile(missionID.String() + "|" + other.String())
)

func TestSnapshotContract(t *testing.T) {
	snapshot := build(t, seed(t))
	var out bytes.Buffer
	if err := status.Write(&out, snapshot); err != nil {
		t.Fatal(err)
	}
	got := eventIDs.ReplaceAll(out.Bytes(), []byte(`"$1":"<id>"`))
	got = missionIDs.ReplaceAll(got, []byte("<mission>"))
	value := jsontext.Value(got)
	if err := value.Indent(); err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join("testdata", "status_v1.json")
	if *update {
		if err := os.WriteFile(golden, append(value, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(append(value, '\n'), want) {
		t.Fatalf("status --json changed; this is the board's contract. Bump status.Version for a breaking change, then run go test ./internal/status -update.\ngot:\n%s", value)
	}
}

func TestNightsUseTheLocalNightStart(t *testing.T) {
	snapshot := build(t, seed(t))
	nights := snapshot.Series.Nights
	if len(nights) != status.Nights {
		t.Fatalf("nights: got %d, want %d", len(nights), status.Nights)
	}
	last, previous := nights[len(nights)-1], nights[len(nights)-2]
	if last.Starts != "2026-12-10T16:30:00Z" {
		t.Fatalf("last night starts: got %s, want 22:00 Kolkata on 10 Dec", last.Starts)
	}
	if last.Clears != 1 || last.LivesLost != 1 || previous.Stuck != 1 {
		t.Fatalf("buckets: last %+v, previous %+v", last, previous)
	}
}

func TestHoursSplitRunsAtLocalHourEdges(t *testing.T) {
	hours := build(t, seed(t)).Series.Hours
	if len(hours) != status.Hours {
		t.Fatalf("hours: got %d, want %d", len(hours), status.Hours)
	}
	last, previous := hours[len(hours)-1], hours[len(hours)-2]
	if last.Starts != "2026-12-10T19:30:00Z" || last.PlayerMinutes != 30 || previous.PlayerMinutes != 30 {
		t.Fatalf("hours: last %+v, previous %+v; want 30 minutes on each side of 01:00 Kolkata", last, previous)
	}
}

type seeded struct {
	store *sqlite.Store
	zone  clock.Zone
	repos config.Repos
}

func seed(t *testing.T) seeded {
	t.Helper()
	store := openStore(t)
	file := sampleFile(t)
	otherFile := sampleFileNamed(t, "older-work")
	pr, err := repo.ParsePRNumber(42)
	if err != nil {
		t.Fatal(err)
	}
	head, err := repo.ParseCommitSHA("0123456789abcdef0123456789abcdef01234567")
	if err != nil {
		t.Fatal(err)
	}
	commit(t, store, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: now.Add(-3 * time.Hour)}, {ID: other, File: otherFile, At: now.Add(-6 * time.Hour)}}})
	commit(t, store, sqlite.Batch{Changes: []sqlite.Change{{Mission: other, Expected: version(t, store, otherFile.Slug), State: engine.Stuck{Reason: engine.StuckCrashed{}}, LivesLeft: file.Lives,
		Cause: engine.PlayerExited{Outcome: engine.Crashed{}, PullRequest: engine.NoPullRequest{}}, At: now.Add(-4 * time.Hour)}}})
	lost, err := mission.ParseLives(file.Lives.Int64() - 1)
	if err != nil {
		t.Fatal(err)
	}
	goals := mission.Goals{{Goal: file.DoneWhen[0], Result: mission.GoalUnmet{}, Evidence: mission.NewEvidence("no digest in the outbox")}, {Goal: file.DoneWhen[1], Result: mission.GoalMet{}, Evidence: mission.NewEvidence("checks green")}}
	commit(t, store, sqlite.Batch{Changes: []sqlite.Change{{Mission: missionID, Expected: version(t, store, file.Slug), State: engine.Playing{Session: sessionID, Since: now.Add(-time.Hour)}, LivesLeft: lost,
		Cause: engine.CheckpointFailed{Goals: goals}, At: now.Add(-2 * time.Hour)}}})
	commit(t, store, sqlite.Batch{Changes: []sqlite.Change{{Mission: missionID, Expected: version(t, store, file.Slug), State: engine.Won{PR: pr, Head: head}, LivesLeft: lost,
		Cause: engine.CIGreen{Head: head}, At: now.Add(-90 * time.Minute)}}})
	slot, err := sqlite.ParseSlot(2)
	if err != nil {
		t.Fatal(err)
	}
	commit(t, store, sqlite.Batch{RunStarts: []sqlite.RunStart{{Run: runID, Mission: other, Session: sessionID, Kind: sqlite.PlayRun{}, Slot: slot, At: now.Add(-time.Hour)}}})
	zone, err := clock.ParseZone("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	settings, err := config.Parse([]byte("repos:\n  - name: api\n    github: example/api\n"), zone)
	if err != nil {
		t.Fatal(err)
	}
	return seeded{store: store, zone: zone, repos: settings.Repos}
}

func build(t *testing.T, in seeded) status.Snapshot {
	t.Helper()
	ctx := t.Context()
	nightStarts, err := clock.ParseTimeOfDay("22:00")
	if err != nil {
		t.Fatal(err)
	}
	limit, _ := sqlite.ParseRecentLimit(50)
	missions, err := in.store.Reader.RecentMissions(ctx, limit)
	if err != nil {
		t.Fatal(err)
	}
	size, _ := sqlite.ParsePageSize(100)
	events, err := in.store.Reader.EventsAfter(ctx, sqlite.FromStart{}, size)
	if err != nil {
		t.Fatal(err)
	}
	window := status.Window(nightStarts, in.zone, now)
	facts, err := in.store.Reader.StateFactsSince(ctx, window)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := in.store.Reader.RunsSince(ctx, window)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := status.Build(status.Request{
		Missions: missions, Bugs: map[id.Request]mission.Text{}, Events: events, Facts: facts, Runs: runs,
		Repos: in.repos, NightStarts: nightStarts, Zone: in.zone, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func openStore(t *testing.T) *sqlite.Store {
	t.Helper()
	store, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "beyond.db"))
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
	t.Cleanup(func() {
		cancel()
		running.Wait()
		if err := store.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return store
}

func commit(t *testing.T, store *sqlite.Store, batch sqlite.Batch) {
	t.Helper()
	if err := store.Writer.Commit(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
}

func version(t *testing.T, store *sqlite.Store, slug mission.Slug) sqlite.Version {
	t.Helper()
	found, err := store.Reader.MissionBySlug(t.Context(), slug)
	if err != nil {
		t.Fatal(err)
	}
	return found.Version
}

func sampleFile(t *testing.T) mission.File {
	return sampleFileNamed(t, "daily-digest")
}

func sampleFileNamed(t *testing.T, name string) mission.File {
	t.Helper()
	zone, _ := clock.ParseZone("UTC")
	by, _ := clock.ParseTimeOfDay("07:00")
	budget, _ := money.ParseUSD("20")
	lives, _ := mission.ParseLives(2)
	slug, err := mission.ParseSlug(name)
	if err != nil {
		t.Fatal(err)
	}
	file, err := mission.Parse(mission.ParseRequest{
		Raw:      []byte("---\nrepo: api\nbase: develop\nboss: [prod-tag]\n---\n# Digest\n## Why\nThe team asked.\n## Done when\n- a digest is sent\n- CI is green\n## Context\nUse Oban.\n## Notes\nShort.\n"),
		Slug:     slug,
		Defaults: mission.Defaults{By: by, Budget: budget, Pace: mission.UseTheTime{}, Lives: lives},
		Now:      now,
		Zone:     zone,
	})
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func mustID[T id.Kind](raw string) T {
	parsed, err := id.Parse[T](raw)
	if err != nil {
		panic(err)
	}
	return parsed
}
