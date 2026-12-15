package serve

import (
	"context"
	"errors"
	"github.com/MobasirSarkar/beyondsleep/internal/account"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/orca"
)

type fakeViewer struct {
	lock      sync.Mutex
	fail      error
	failRows  error
	failSend  error
	opened    []orca.OpenRequest
	closed    int
	described []orca.RowRequest
	sent      []string
	// onOpen and onSend act as the tab: they run beyond player's and Claude's side.
	onOpen   func(orca.OpenRequest)
	onSend   func(string)
	accounts account.List
}

func (f *fakeViewer) ClaudeAccounts(context.Context) (account.List, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.accounts, nil
}

func (f *fakeViewer) Open(_ context.Context, request orca.OpenRequest) (orca.Terminal, error) {
	f.lock.Lock()
	f.opened = append(f.opened, request)
	act, fail := f.onOpen, f.fail
	f.lock.Unlock()
	if act != nil && fail == nil {
		act(request)
	}
	return orca.Terminal{}, fail
}

func (f *fakeViewer) Send(_ context.Context, _ orca.Terminal, text string) error {
	f.lock.Lock()
	f.sent = append(f.sent, text)
	act, fail := f.onSend, f.failSend
	f.lock.Unlock()
	if act != nil && fail == nil {
		act(text)
	}
	return fail
}

func (f *fakeViewer) counts() (int, int) {
	f.lock.Lock()
	defer f.lock.Unlock()
	return len(f.opened), f.closed
}

func logOf(t *testing.T, request orca.OpenRequest) string {
	t.Helper()
	watched, isLog := request.Command.(orca.WatchLog)
	if !isLog {
		t.Fatalf("command: got %#v, want a run log", request.Command)
	}
	return watched.Path
}

func (f *fakeViewer) Close(context.Context, orca.Terminal) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.closed++
	return nil
}

func (f *fakeViewer) Describe(_ context.Context, row orca.RowRequest) error {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.described = append(f.described, row)
	return f.failRows
}

func (f *fakeViewer) rows() []orca.RowRequest {
	f.lock.Lock()
	defer f.lock.Unlock()
	return slices.Clone(f.described)
}

func watchedHarness(t *testing.T, viewer *fakeViewer) (*harness, *os.Root) {
	t.Helper()
	h := newHarness(t, 1)
	runs, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runs.Close() })
	h.server.deps.Watching = WatchingIn{Viewer: viewer, Runs: runs, Players: PlayersInLog{}}
	return h, runs
}

func TestARunningPlayerIsShownAndItsLogMirrored(t *testing.T) {
	viewer := &fakeViewer{}
	h, runs := watchedHarness(t, viewer)
	h.addMission(t, "digest")
	var seen string
	h.players.next = []func(claude.Invocation) claude.Result{func(invocation claude.Invocation) claude.Result {
		mirror, mirrored := invocation.Mirror.(claude.MirrorTo)
		if !mirrored {
			t.Errorf("mirror: got %#v", invocation.Mirror)
			return finished(invocation)
		}
		_, _ = io.WriteString(mirror.Writer, `{"type":"system"}`+"\n")
		raw, err := os.ReadFile(logOf(t, viewer.opened[0]))
		if err != nil {
			t.Error(err)
		}
		seen = string(raw)
		return finished(invocation)
	}}
	h.step(t, "Playing")

	if len(viewer.opened) != 1 || viewer.closed != 1 {
		t.Fatalf("opened %d, closed %d; want one of each", len(viewer.opened), viewer.closed)
	}
	request := viewer.opened[0]
	if request.Title != "Mission: digest" || request.Worktree != h.players.calls()[0].Dir || !strings.HasPrefix(logOf(t, request), runs.Name()) {
		t.Errorf("open request: %#v", request)
	}
	if seen != `{"type":"system"}`+"\n" {
		t.Errorf("the log must hold the stream while the player runs: %q", seen)
	}
	if _, err := os.Stat(logOf(t, request)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the log must go when the player ends: %v", err)
	}
}

func TestAFailedViewStillPlaysAndKeepsTheLog(t *testing.T) {
	viewer := &fakeViewer{fail: errors.New("orca is down")}
	h, runs := watchedHarness(t, viewer)
	h.addMission(t, "digest")
	var seen string
	h.players.next = []func(claude.Invocation) claude.Result{func(invocation claude.Invocation) claude.Result {
		mirror, mirrored := invocation.Mirror.(claude.MirrorTo)
		if !mirrored {
			t.Errorf("mirror: got %#v, want the log even without a tab", invocation.Mirror)
			return finished(invocation)
		}
		_, _ = io.WriteString(mirror.Writer, `{"type":"system"}`+"\n")
		raw, err := os.ReadFile(logOf(t, viewer.opened[0]))
		if err != nil {
			t.Error(err)
		}
		seen = string(raw)
		return finished(invocation)
	}}
	h.step(t, "Playing")

	if seen != `{"type":"system"}`+"\n" {
		t.Errorf("the log must hold the stream so beyond watch works by hand: %q", seen)
	}
	logs := h.logs.String()
	if viewer.closed != 0 || !strings.Contains(logs, "orca is down") || !strings.Contains(logs, "beyond watch "+logOf(t, viewer.opened[0])) {
		t.Errorf("closed %d; log %q; want the error and the watch command", viewer.closed, logs)
	}
	if entries, _ := os.ReadDir(runs.Name()); len(entries) != 0 {
		t.Errorf("the log must go when the player ends: %d files", len(entries))
	}
}

func TestNoWatchingMeansNoMirror(t *testing.T) {
	h := newHarness(t, 1)
	h.server.deps.Watching = NotWatching{}
	h.addMission(t, "digest")
	h.step(t, "Playing")
	if _, mirrored := h.players.calls()[0].Mirror.(claude.NoMirror); !mirrored {
		t.Errorf("mirror: got %#v", h.players.calls()[0].Mirror)
	}
}
