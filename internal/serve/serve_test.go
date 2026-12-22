package serve

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/intake"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
	"github.com/MobasirSarkar/beyondsleep/pkg/dirusers"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

type harness struct {
	server  *Server
	store   *sqlite.Store
	players *fakePlayers
	ci      *fakeCI
	config  config.Config
	base    baseRepo
	logs    *lockedBuffer
	folders *fakeFolders
	removed []string
}

type fakeFolders struct{ use dirusers.Use }

type fakePlayers struct {
	lock    sync.Mutex
	next    []func(claude.Invocation) claude.Result
	block   chan struct{}
	invoked []claude.Invocation
}

type fakeCI struct {
	pullRequest engine.PullRequest
	checks      github.CIStatus
	log         string
	prState     github.PRState
	bases       map[repo.PRNumber]repo.Branch
}

type fakeWorktrees struct {
	dir     string
	removed *[]string
}

var slotOne = func() sqlite.PlayerSlot {
	slot, err := sqlite.ParseSlot(1)
	if err != nil {
		panic(err)
	}
	return slot
}()

func TestMain(m *testing.M) {
	switch {
	case os.Getenv(helperClientEnv) != "":
		os.Exit(runClientHelper())
	case os.Getenv(helperServerEnv) != "":
		os.Exit(runServerHelper())
	case os.Getenv(helperFloodEnv) != "":
		os.Exit(runFloodHelper())
	}
	os.Exit(leakcheck.Main(m))
}

func TestFullLifecycleEndsInWon(t *testing.T) {
	h := newHarness(t, 2)
	h.addMission(t, "digest")
	h.players.next = []func(claude.Invocation) claude.Result{finished, finished}
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}

	h.step(t, "Playing")
	h.step(t, "WaitingCI")
	h.ci.checks = github.CIFailed{Head: sha("a"), Checks: []github.FailedCheck{{Name: "test", RunID: github.ActionsRun{Number: "9"}}}}
	h.ci.log = "--- FAIL: TestDigest"
	h.step(t, "Playing")
	h.step(t, "WaitingCI")
	h.ci.checks = github.CIPassed{Head: sha("b")}
	h.step(t, "Won")

	if won := h.mission(t, "digest").State.(engine.Won); won.Head != sha("b") {
		t.Errorf("won at %s, want the green head", won.Head)
	}
	calls := h.players.calls()
	if len(calls) != 2 {
		t.Fatalf("got %d claude runs, want 2: a green head starts no further run", len(calls))
	}
	if !has(calls[1].Args, "--resume") || !strings.Contains(calls[1].Prompt, "--- FAIL: TestDigest") {
		t.Errorf("CI red must resume the same session with the log: %v", calls[1].Args)
	}
	for i, call := range calls {
		if !has(call.Args, "/base/packs/team") || !has(call.Args, "/state/guidance.md") {
			t.Errorf("run %d: every player gets the packs and the guidance: %v", i, call.Args)
		}
	}
	if calls[0].Env[1] == calls[1].Env[1] {
		t.Error("every run needs a fresh run token")
	}
}

func TestAPlayerThatPushesNoFixForRedCIStopsTheMission(t *testing.T) {
	h := newHarness(t, 2)
	h.addMission(t, "digest")
	h.players.next = []func(claude.Invocation) claude.Result{finished, finished, finished, finished}
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}
	h.step(t, "Playing")
	h.step(t, "WaitingCI")
	h.ci.checks = github.CIFailed{Head: sha("a"), Checks: []github.FailedCheck{{Name: "lint"}}}
	h.step(t, "Playing")
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("b")}
	h.step(t, "WaitingCI")
	h.ci.checks = github.CIFailed{Head: sha("b"), Checks: []github.FailedCheck{{Name: "lint"}}}
	h.step(t, "Playing")
	h.step(t, "WaitingCI")
	h.step(t, "Stuck")

	if got, want := h.mission(t, "digest").State, (engine.Stuck{Reason: engine.StuckStillRed{Head: sha("b")}}); got != want {
		t.Errorf("got %#v, want %#v", got, want)
	}
	if calls := len(h.players.calls()); calls != 3 {
		t.Errorf("got %d claude runs, want 3: one to play and one for each red commit", calls)
	}
}

func TestHistoryKeepsWhyEachChangeHappened(t *testing.T) {
	h := newHarness(t, 2)
	h.addMission(t, "digest")
	h.players.next = []func(claude.Invocation) claude.Result{finished, finished}
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}
	h.step(t, "Playing")
	h.step(t, "WaitingCI")
	h.ci.checks = github.CIFailed{Head: sha("a"), Checks: []github.FailedCheck{{Name: "lint"}}}
	h.step(t, "Playing")
	h.step(t, "WaitingCI")
	h.ci.checks = github.CIPassed{Head: sha("b")}
	h.step(t, "Won")

	size, _ := sqlite.ParsePageSize(50)
	page, err := h.store.Reader.EventsAfter(t.Context(), sqlite.FromStart{}, size)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	var red engine.CIRed
	for _, event := range page.Events {
		observed, isObserved := event.Cause.(sqlite.Observed)
		if !isObserved {
			kinds = append(kinds, fmt.Sprintf("%T", event.Cause))
			continue
		}
		kinds = append(kinds, fmt.Sprintf("%T", observed.Observation))
		if o, isRed := observed.Observation.(engine.CIRed); isRed {
			red = o
		}
	}
	want := []string{"sqlite.MissionQueued", "engine.SlotOpen", "engine.PlayerExited", "engine.CIRed", "engine.PlayerExited", "engine.CIGreen"}
	if !slices.Equal(kinds, want) {
		t.Fatalf("event causes:\n got %v\nwant %v", kinds, want)
	}
	if len(red.Checks) != 1 || red.Checks[0].String() != "lint" {
		t.Errorf("CI red keeps the failing check: got %v", red.Checks)
	}
}

func TestEachPlayerGetsItsOwnSlot(t *testing.T) {
	h := newHarness(t, 2)
	h.addMission(t, "first")
	h.addMission(t, "second")
	h.players.block = make(chan struct{})

	h.server.tick(t.Context())
	slots := map[int64]string{}
	for _, slug := range []string{"first", "second"} {
		open, isOpen := h.mission(t, slug).Run.(sqlite.OpenRun)
		if player, hasSlot := open.Slot.(sqlite.PlayerSlot); isOpen && hasSlot {
			slots[player.Int64()] = slug
		}
	}
	close(h.players.block)
	h.server.players.Wait()
	if len(slots) != 2 || slots[1] == "" || slots[2] == "" {
		t.Fatalf("two players need slots 1 and 2: got %v", slots)
	}
}

func TestRestartResumesALostPlayerAndClosesItsOpenRun(t *testing.T) {
	h := newHarness(t, 2)
	missionID := h.addMission(t, "lost")
	current := h.mission(t, "lost")
	session := id.New[id.Session]()
	h.commit(t, sqlite.Batch{
		Changes:   []sqlite.Change{{Mission: missionID, Expected: current.Version, State: engine.Playing{Session: session, Since: time.Now()}, Cause: engine.SlotOpen{Session: session}, At: time.Now()}},
		RunStarts: []sqlite.RunStart{{Run: id.New[id.Run](), Mission: missionID, Session: session, Kind: sqlite.PlayRun{}, Slot: slotOne, At: time.Now()}},
	})
	h.players.next = []func(claude.Invocation) claude.Result{finished}

	h.step(t, "Playing")

	calls := h.players.calls()
	if len(calls) != 1 || !has(calls[0].Args, "--resume") || !has(calls[0].Args, session.String()) {
		t.Fatalf("want one resume of session %s, got %v", session, calls)
	}
	if !strings.Contains(calls[0].Prompt, "engine restarted") {
		t.Errorf("resume prompt: %q", calls[0].Prompt)
	}
}

func TestQueuedMissionsWaitForAFreeSlot(t *testing.T) {
	h := newHarness(t, 1)
	h.addMission(t, "first")
	h.addMission(t, "second")
	h.players.block = make(chan struct{})

	h.server.tick(t.Context())
	states := map[string]string{}
	for _, slug := range []string{"first", "second"} {
		states[slug] = fmt.Sprintf("%T", h.mission(t, slug).State)
	}
	close(h.players.block)
	h.server.players.Wait()
	if states["first"] != "engine.Playing" || states["second"] != "engine.Queued" {
		t.Fatalf("with one slot: got %v", states)
	}
}

func TestBugReportMakesTheMissionStuck(t *testing.T) {
	h := newHarness(t, 1)
	missionID := h.addMission(t, "broken")
	h.players.next = []func(claude.Invocation) claude.Result{func(invocation claude.Invocation) claude.Result {
		run := h.openRun(t, "broken")
		h.commit(t, sqlite.Batch{BugReports: []sqlite.BugReport{{ID: id.New[id.Request](), Mission: missionID, Run: run, Body: text(t, "gh is not logged in"), At: time.Now()}}})
		return finished(invocation)
	}}
	h.step(t, "Playing")
	h.step(t, "Stuck")
	stuck := h.mission(t, "broken").State.(engine.Stuck)
	if _, reported := stuck.Reason.(engine.StuckBugReported); !reported {
		t.Fatalf("reason: got %#v, want StuckBugReported", stuck.Reason)
	}
}

func newHarness(t *testing.T, slots int) *harness {
	t.Helper()
	store, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "beyond.db"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var writer sync.WaitGroup
	writer.Go(func() { _ = store.Writer.Run(ctx) })
	t.Cleanup(func() {
		cancel()
		writer.Wait()
		_ = store.Close()
	})
	zone, _ := clock.ParseZone("UTC")
	parsed, err := config.Parse(fmt.Appendf(nil, "players: %d\nrepos:\n  - name: api\n    github: o/api\n    base: main\n", slots), zone)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{store: store, players: &fakePlayers{}, ci: &fakeCI{checks: github.CIPending{Head: sha("a")}}, config: parsed, base: newBaseRepo(t), logs: &lockedBuffer{}, folders: &fakeFolders{use: dirusers.Unused{}}}
	h.server = New(Dependencies{
		Config:     parsed,
		Store:      store,
		Players:    h.players,
		CI:         h.ci,
		Worktrees:  fakeWorktrees{dir: t.TempDir(), removed: &h.removed},
		ClaudeHome: t.TempDir(),
		Missions:   intake.NewSource("git", h.base.clone, gitEnv(t)),
		Folders:    h.folders,
		SocketPath: "/tmp/beyond.sock",
		Packs: func() (claude.Packs, error) {
			return claude.Packs{PluginDirs: []string{"/base/packs/team"}, Guidance: claude.GuidanceFile{Path: "/state/guidance.md"}}, nil
		},
		Logger: slog.New(slog.NewTextHandler(h.logs, nil)),
	})
	return h
}

func (h *harness) step(t *testing.T, want string) {
	t.Helper()
	h.server.tick(t.Context())
	h.server.players.Wait()
	list, err := h.store.Reader.ActiveMissions(t.Context())
	missions := list.Missions
	if err != nil {
		t.Fatal(err)
	}
	state := h.lastState(t)
	if len(missions) > 0 {
		state = strings.TrimPrefix(fmt.Sprintf("%T", missions[0].State), "engine.")
	}
	if state != want {
		t.Fatalf("after tick: got %s, want %s", state, want)
	}
}

func (h *harness) lastState(t *testing.T) string {
	t.Helper()
	for _, slug := range []string{"digest", "broken", "lost"} {
		parsed, _ := mission.ParseSlug(slug)
		found, err := h.store.Reader.MissionBySlug(t.Context(), parsed)
		if err == nil {
			return strings.TrimPrefix(fmt.Sprintf("%T", found.State), "engine.")
		}
	}
	return "none"
}

func (h *harness) addMission(t *testing.T, slug string) id.Mission {
	t.Helper()
	return h.addMissionAfter(t, slug, "")
}

// addMissionAfter adds a mission whose front matter carries an after line,
// such as "after: [first]"; an empty line adds none.
func (h *harness) addMissionAfter(t *testing.T, slug, after string) id.Mission {
	t.Helper()
	if after != "" {
		after += "\n"
	}
	parsedSlug, _ := mission.ParseSlug(slug)
	file, err := mission.Parse(mission.ParseRequest{
		Raw:      []byte("---\nrepo: api\n" + after + "by: \"" + time.Now().Add(3*time.Hour).UTC().Format(time.RFC3339) + "\"\n---\n# Digest\n## Why\nAsked.\n## Done when\n- a digest is sent\n- CI is green\n"),
		Slug:     parsedSlug,
		Defaults: h.config.Defaults,
		Now:      time.Now(),
		Zone:     h.config.Zone,
	})
	if err != nil {
		t.Fatal(err)
	}
	missionID := id.New[id.Mission]()
	h.commit(t, sqlite.Batch{NewMissions: []sqlite.NewMission{{ID: missionID, File: file, At: time.Now()}}})
	return missionID
}

func (h *harness) mission(t *testing.T, slug string) sqlite.Mission {
	t.Helper()
	parsed, _ := mission.ParseSlug(slug)
	found, err := h.store.Reader.MissionBySlug(t.Context(), parsed)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func (h *harness) openRun(t *testing.T, slug string) id.Run {
	t.Helper()
	open, isOpen := h.mission(t, slug).Run.(sqlite.OpenRun)
	if !isOpen {
		t.Fatal("no open run")
	}
	return open.Run
}

func (h *harness) commit(t *testing.T, batch sqlite.Batch) {
	t.Helper()
	if err := h.store.Writer.Commit(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
}

func (f *fakePlayers) Run(ctx context.Context, invocation claude.Invocation, started func(sandbox.Namespace)) (claude.Result, error) {
	started(sandbox.Namespace{})
	f.lock.Lock()
	f.invoked = append(f.invoked, invocation)
	behave := finished
	if len(f.next) > 0 {
		behave, f.next = f.next[0], f.next[1:]
	}
	block := f.block
	f.lock.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return claude.Result{Exit: claude.Crashed{Detail: "stopped"}, Cost: claude.UnknownCost{}}, nil
		}
	}
	return behave(invocation), nil
}

func (f *fakePlayers) calls() []claude.Invocation {
	f.lock.Lock()
	defer f.lock.Unlock()
	return append([]claude.Invocation(nil), f.invoked...)
}

func (f *fakeCI) PullRequest(context.Context, repo.FullName, repo.Branch) (engine.PullRequest, error) {
	if f.pullRequest == nil {
		return engine.NoPullRequest{}, nil
	}
	return f.pullRequest, nil
}

func (f *fakeCI) Checks(context.Context, repo.FullName, repo.PRNumber) (github.CIStatus, error) {
	return f.checks, nil
}

func (f *fakeCI) FailedLog(context.Context, repo.FullName, github.ActionsRun) (string, error) {
	return f.log, nil
}

func (f *fakeCI) DefaultBranch(context.Context, repo.FullName) (repo.Branch, error) {
	return repo.ParseBranch("main")
}

func (f *fakeCI) Base(_ context.Context, _ repo.FullName, pr repo.PRNumber) (repo.Branch, error) {
	if base, found := f.bases[pr]; found {
		return base, nil
	}
	return repo.ParseBranch("main")
}

func (f *fakeCI) PRState(context.Context, repo.FullName, repo.PRNumber) (github.PRState, error) {
	if f.prState == nil {
		return github.PRNotMerged{State: "open"}, nil
	}
	return f.prState, nil
}

func (f *fakeFolders) Find(string) (dirusers.Use, error) {
	return f.use, nil
}

func (f fakeWorktrees) Dir(mission.Slug) string {
	return f.dir
}

func (f fakeWorktrees) Remove(_ context.Context, _ repo.Name, slug mission.Slug, how gitwork.Removal) error {
	*f.removed = append(*f.removed, fmt.Sprintf("%s %T", slug, how))
	return nil
}

func (f fakeWorktrees) Clone(repo.Name) string {
	return "/state/repos/api"
}

func (f fakeWorktrees) Prepare(_ context.Context, request gitwork.WorktreeRequest) (gitwork.Worktree, error) {
	branch, err := gitwork.BranchFor(request.Mission)
	return gitwork.Worktree{Dir: f.dir, Branch: branch}, err
}

func finished(claude.Invocation) claude.Result {
	return claude.Result{Exit: claude.Finished{}, Cost: claude.UnknownCost{}}
}

func has(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

func sha(char string) repo.CommitSHA {
	parsed, _ := repo.ParseCommitSHA(strings.Repeat(char, 40))
	return parsed
}

func mustPR(t *testing.T, raw int64) repo.PRNumber {
	t.Helper()
	pr, err := repo.ParsePRNumber(raw)
	if err != nil {
		t.Fatal(err)
	}
	return pr
}

func text(t *testing.T, raw string) mission.Text {
	t.Helper()
	parsed, err := mission.ParseText(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
