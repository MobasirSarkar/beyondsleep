package board_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
	"github.com/MobasirSarkar/beyondsleep/internal/stream"
)

const (
	firstEvent  = "019b0a00-0000-7000-8000-000000000001"
	secondEvent = "019b0a00-0000-7000-8000-000000000002"
)

type scriptedArena struct {
	replies []reply
	cursors []source.Cursor
}

type reply struct {
	snapshot status.Snapshot
	err      error
}

func (a *scriptedArena) Sync(_ context.Context, cursor source.Cursor) (status.Snapshot, error) {
	a.cursors = append(a.cursors, cursor)
	next := a.replies[0]
	a.replies = a.replies[1:]
	return next.snapshot, next.err
}

func (a *scriptedArena) Follow(ctx context.Context, _ func(stream.Event) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (a *scriptedArena) Host() string { return "arena" }

func TestFeedMergesPagesAndTracksHealth(t *testing.T) {
	start := time.Date(2026, 12, 10, 22, 0, 0, 0, time.UTC)
	now := start
	arena := &scriptedArena{replies: []reply{
		{err: errors.New("ssh: no route")},
		{snapshot: status.Snapshot{Zone: "UTC", Missions: []status.Mission{{ID: "m1"}}, Events: []status.Event{{ID: firstEvent}}, Page: status.Page{Next: firstEvent, State: "complete"}, Corrupt: []status.CorruptRow{{Table: "events", Row: "1"}}}},
		{snapshot: status.Snapshot{Zone: "UTC", Missions: []status.Mission{{ID: "m1"}, {ID: "m2"}}, Events: []status.Event{{ID: firstEvent}, {ID: secondEvent}}, Page: status.Page{Next: secondEvent, State: "complete"}, Corrupt: []status.CorruptRow{{Table: "events", Row: "1"}}}},
		{err: errors.New("ssh: timed out")},
		{err: errors.New("ssh: still down")},
	}}
	feed := board.NewFeed(arena, func() time.Time { return now })
	if _, waiting := feed.View().Health.(board.Waiting); !waiting {
		t.Fatalf("a new feed waits: %#v", feed.View().Health)
	}
	seen := feed.View().Version
	select {
	case <-feed.After(seen):
		t.Fatal("no change yet")
	default:
	}
	waiting := feed.After(seen)
	_ = feed.Refresh(t.Context())
	for name, changed := range map[string]<-chan struct{}{"a waiting reader": waiting, "a late reader": feed.After(seen)} {
		select {
		case <-changed:
		default:
			t.Fatalf("%s must see the poll", name)
		}
	}
	if feed.View().Version != seen+1 {
		t.Fatalf("version: %d", feed.View().Version)
	}
	if down, isDown := feed.View().Health.(board.Down); !isDown || down.Problem != "ssh: no route" {
		t.Fatalf("a failure before any snapshot is down: %#v", feed.View().Health)
	}
	_ = feed.Refresh(t.Context())
	now = start.Add(time.Minute)
	_ = feed.Refresh(t.Context())
	view := feed.View()
	if len(view.Snapshot.Missions) != 2 || len(view.Snapshot.Events) != 2 || view.Snapshot.Events[0].ID != secondEvent || len(view.Snapshot.Corrupt) != 1 {
		t.Fatalf("merged view: %+v", view.Snapshot)
	}
	if fresh, isFresh := view.Health.(board.Fresh); !isFresh || !fresh.At.Equal(start.Add(time.Minute)) {
		t.Fatalf("health: %#v", view.Health)
	}
	now = start.Add(2 * time.Minute)
	_ = feed.Refresh(t.Context())
	_ = feed.Refresh(t.Context())
	stale, isStale := feed.View().Health.(board.Stale)
	if !isStale || !stale.At.Equal(start.Add(time.Minute)) || stale.Problem != "ssh: still down" || len(feed.View().Snapshot.Missions) != 2 {
		t.Fatalf("a failure after a snapshot keeps it and goes stale: %#v", feed.View().Health)
	}
	wantCursors := []string{"start", "start", firstEvent, secondEvent, secondEvent}
	for index, cursor := range arena.cursors {
		got := "start"
		if after, isAfter := cursor.(source.AfterEventID); isAfter {
			got = after.Event.String()
		}
		if got != wantCursors[index] {
			t.Errorf("poll %d asked from %s, want %s", index, got, wantCursors[index])
		}
	}
}

func TestNeedsComeFromStuckMissions(t *testing.T) {
	missions := []status.Mission{
		{ID: "a", State: status.State{Name: "won"}},
		{ID: "b", State: status.State{Name: "stuck", Reason: "bug_reported"}, BugReport: "port refused"},
		{ID: "c", State: status.State{Name: "stuck", Reason: "crashed"}},
		{ID: "d", State: status.State{Name: "stuck", Reason: "deadline"}},
		{ID: "e", State: status.State{Name: "playing"}},
	}
	events := []status.Event{{Mission: "b", At: "2026-12-10T23:00:00Z"}, {Mission: "c", At: "2026-12-10T22:00:00Z"}, {Mission: "c", At: "2026-12-11T01:00:00Z"}, {Mission: "d", At: "bad"}}
	needs := board.Needs(missions, events)
	got := []string{}
	for _, need := range needs {
		got = append(got, need.Mission.ID+":"+board.NeedName(need.Kind))
	}
	if !reflect.DeepEqual(got, []string{"c:Stuck", "b:Bug report", "d:Stuck"}) {
		t.Fatalf("needs: %v", got)
	}
	if report, isReport := needs[1].Kind.(board.BugReport); !isReport || report.Request != "port refused" {
		t.Errorf("bug report kind: %#v", needs[1].Kind)
	}
	for _, reason := range []string{"no_pull_request", "crashed", "budget_spent", "bug_reported", "deadline", "still_red", "new_reason"} {
		if text := board.StuckReason(reason); text == "" || text == reason {
			t.Errorf("reason %s: %q", reason, text)
		}
	}
}

func TestReposShowUnpushedWork(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	workspace := t.TempDir()
	remote := filepath.Join(t.TempDir(), "remote.git")
	gitRun(t, "", "init", "--bare", "-b", "main", remote)
	clone := filepath.Join(workspace, "api")
	gitRun(t, "", "clone", remote, clone)
	commit(t, clone, "first")
	gitRun(t, clone, "push", "-u", "origin", "main")
	commit(t, clone, "second: not pushed")
	if err := os.WriteFile(filepath.Join(clone, "dirty.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitRun(t, "", "init", "-b", "main", filepath.Join(workspace, "local-only"))
	if err := os.MkdirAll(filepath.Join(workspace, "not-a-repo"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(workspace, ".hidden", ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	repos, err := board.ReadRepos(t.Context(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 || repos[0].Name != "api" || repos[1].Name != "local-only" {
		t.Fatalf("repos: %+v", repos)
	}
	api := repos[0]
	tracked, isTracked := api.Track.(board.Tracked)
	if !isTracked || api.Branch != "main" || api.Changed != 1 || tracked.Ahead != 1 || tracked.Behind != 0 || tracked.Upstream != "origin/main" {
		t.Fatalf("api: %+v", api)
	}
	if len(tracked.Unpushed) != 1 || tracked.Unpushed[0].Subject != "second: not pushed" || tracked.Unpushed[0].At.IsZero() || len(tracked.Unpushed[0].Hash) < 7 {
		t.Fatalf("unpushed: %+v", tracked.Unpushed)
	}
	if _, noUpstream := repos[1].Track.(board.NoUpstream); !noUpstream {
		t.Fatalf("local-only: %+v", repos[1])
	}
}

func commit(t *testing.T, dir, message string) {
	t.Helper()
	gitRun(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--allow-empty", "-m", message)
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	command := exec.CommandContext(t.Context(), "git", args...)
	command.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
