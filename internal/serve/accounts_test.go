package serve

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/account"
	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func twoAccounts(t *testing.T, h *harness) (account.Account, account.Account) {
	t.Helper()
	viewer := &fakeViewer{}
	runs, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runs.Close() })
	list := account.List{}
	for _, raw := range []string{"41e5dad1-af99-4f5e-b97a-4a8d77e70307", "0b3e6c1a-2f4d-4a7b-9c8e-1d2f3a4b5c6d"} {
		parsed, err := account.ParseID(raw)
		if err != nil {
			t.Fatal(err)
		}
		home, err := account.ParseHome(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, account.Account{ID: parsed, Home: home})
	}
	viewer.accounts = list
	h.server.deps.Watching = WatchingIn{Viewer: viewer, Runs: runs, Players: PlayersInLog{}}
	return list[0], list[1]
}

func homeOfRun(invocation claude.Invocation) string {
	for _, pair := range invocation.Env {
		if home, found := strings.CutPrefix(pair, "CLAUDE_CONFIG_DIR="); found {
			return home
		}
	}
	return ""
}

// hitLimit acts as Claude stopped by the account's usage limit: the reply in
// its transcript is the limit, and the run ends.
func hitLimit(t *testing.T, h *harness, until time.Time) func(claude.Invocation) claude.Result {
	return func(invocation claude.Invocation) claude.Result {
		session, err := id.Parse[id.Session](sessionArg(invocation.Args))
		if err != nil {
			t.Error(err)
			return finished(invocation)
		}
		path := claude.TranscriptPath(homeOfRun(invocation), invocation.Dir, session)
		line := `{"type":"assistant","timestamp":"` + time.Now().UTC().Format(time.RFC3339Nano) + `","apiError":"usage_limit_reached","apiErrorParams":{"rate_limit_info":{"resetsAt":` + strconv.FormatInt(until.Unix(), 10) + `}}}` + "\n"
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Error(err)
		}
		if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
			t.Error(err)
		}
		return claude.Result{Exit: claude.Crashed{Detail: "usage limit"}, Cost: claude.UnknownCost{}, Output: claude.NoOutput{}}
	}
}

func TestAUsageLimitRestsTheMissionAndResumesOnAnotherAccountWithoutALife(t *testing.T) {
	h := newHarness(t, 1)
	first, second := twoAccounts(t, h)
	h.addMission(t, "digest")
	lives := h.mission(t, "digest").LivesLeft
	h.players.next = []func(claude.Invocation) claude.Result{hitLimit(t, h, time.Now().Add(2*time.Hour)), finished}

	h.step(t, "Playing")
	h.step(t, "Resting")
	h.step(t, "Playing")

	calls := h.players.calls()
	if len(calls) != 2 {
		t.Fatalf("got %d runs, want 2", len(calls))
	}
	if homeOfRun(calls[0]) != first.Home.String() || homeOfRun(calls[1]) != second.Home.String() {
		t.Errorf("homes: got %s then %s, want the first account then the second", homeOfRun(calls[0]), homeOfRun(calls[1]))
	}
	if !has(calls[1].Args, "--resume") || !has(calls[1].Args, sessionArg(calls[0].Args)) {
		t.Errorf("the rest must resume the same session: %v", calls[1].Args)
	}
	if got := h.mission(t, "digest").LivesLeft; got != lives {
		t.Errorf("lives: got %s, want %s: a usage limit costs no life", got, lives)
	}
	rests, err := h.store.Reader.AccountRests(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, resting := rests[first.ID]; !resting || len(rests) != 1 {
		t.Errorf("rests: got %v, want only the first account", rests)
	}
}

func TestEveryAccountAtItsLimitHoldsNewMissions(t *testing.T) {
	h := newHarness(t, 1)
	first, second := twoAccounts(t, h)
	later := time.Now().Add(time.Hour)
	h.commit(t, sqlite.Batch{Rests: []account.Rest{{Account: first.ID, Until: later}, {Account: second.ID, Until: later}}})
	h.addMission(t, "digest")

	h.step(t, "Queued")
	if calls := h.players.calls(); len(calls) != 0 {
		t.Fatalf("got %d runs while every account rests", len(calls))
	}
}

func TestCloseStopsThePlayerAndCleanupKeepsTheBranch(t *testing.T) {
	h := newHarness(t, 1)
	h.addMission(t, "digest")
	h.players.block = make(chan struct{})
	h.server.tick(t.Context())

	slug, err := mission.ParseSlug("digest")
	if err != nil {
		t.Fatal(err)
	}
	response := h.server.handleOwner(t.Context(), closeRequest{slug: slug, note: text(t, "merged by hand in another PR")})
	if response.Status != StatusOK {
		t.Fatalf("close: %+v", response)
	}
	h.server.players.Wait()
	h.server.tick(t.Context())
	h.server.cleanUp(t.Context(), time.Now().Add(cleanupEvery))
	closed, isClosed := h.mission(t, "digest").State.(engine.Closed)
	if !isClosed || closed.Note.String() != "merged by hand in another PR" {
		t.Fatalf("state: got %#v, want Closed with the note", h.mission(t, "digest").State)
	}
	if want := []string{"digest gitwork.Dropped"}; !slices.Equal(h.removed, want) {
		t.Errorf("cleanup: got %v, want %v", h.removed, want)
	}
	if again := h.server.handleOwner(t.Context(), closeRequest{slug: slug, note: text(t, "twice")}); again.Status != StatusErr {
		t.Errorf("closing a closed mission: got %+v", again)
	}
}

func TestCleanupRemovesAWonMissionOnlyOnceItsPullRequestIsMerged(t *testing.T) {
	h := newHarness(t, 1)
	missionID := h.addMission(t, "digest")
	current := h.mission(t, "digest")
	h.commit(t, sqlite.Batch{Changes: []sqlite.Change{{Mission: missionID, Expected: current.Version, State: engine.Won{PR: mustPR(t, 5), Head: sha("a")}, LivesLeft: current.LivesLeft, Cause: engine.SlotOpen{Session: id.New[id.Session]()}, At: time.Now()}}})

	h.server.cleanUp(t.Context(), time.Now())
	if len(h.removed) != 0 {
		t.Fatalf("an open pull request's worktree was removed: %v", h.removed)
	}
	h.ci.prState = github.PRMerged{Head: sha("a")}
	h.server.cleanUp(t.Context(), time.Now())
	if len(h.removed) != 0 {
		t.Fatalf("cleanup ran again before its interval: %v", h.removed)
	}
	h.server.cleanUp(t.Context(), time.Now().Add(cleanupEvery))
	if want := []string{"digest gitwork.Landed"}; !slices.Equal(h.removed, want) {
		t.Errorf("cleanup: got %v, want %v", h.removed, want)
	}
}

func TestResumeByMovesAPassedDeadline(t *testing.T) {
	h := newHarness(t, 1)
	stuckOnABug(t, h, "broken")
	current := h.mission(t, "broken")
	h.commit(t, sqlite.Batch{Changes: []sqlite.Change{{Mission: current.ID, Expected: current.Version, State: engine.Stuck{Reason: engine.StuckDeadline{At: time.Now().Add(-time.Minute)}}, LivesLeft: current.LivesLeft, Cause: engine.SlotsFull{}, At: time.Now()}}})
	h.commit(t, sqlite.Batch{Deadlines: []sqlite.NewDeadline{{Mission: current.ID, Deadline: mission.NewDeadline(time.Now().Add(-time.Minute))}}})

	refused := h.server.resume(t.Context(), resumeOf(t, "broken", "more time"))
	if refused.Status != StatusErr || !strings.Contains(refused.Message, "--by") {
		t.Fatalf("resume past the deadline: got %+v, want a refusal naming --by", refused)
	}
	request := resumeOf(t, "broken", "more time")
	by := time.Now().Add(6 * time.Hour).UTC().Format(time.RFC3339)
	request.deadline = moveDeadline{by: by}
	response := h.server.resume(t.Context(), request)
	h.server.players.Wait()
	if response.Status != StatusOK {
		t.Fatalf("resume --by: %+v", response)
	}
	if got := h.mission(t, "broken").File.Deadline.Time().UTC().Format(time.RFC3339); got != by {
		t.Errorf("deadline: got %s, want %s", got, by)
	}
}
