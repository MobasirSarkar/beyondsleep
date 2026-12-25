package serve

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/orca"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

var subagentsRunning = engine.RunningWork{engine.WorkSubagent, engine.WorkSubagent}

// brokenCI cannot read pull requests until it is mended.
type brokenCI struct {
	*fakeCI
	mended chan struct{}
}

func (b brokenCI) PullRequest(ctx context.Context, name repo.FullName, branch repo.Branch) (engine.PullRequest, error) {
	select {
	case <-b.mended:
		return b.fakeCI.PullRequest(ctx, name, branch)
	default:
		return nil, errors.New("gh is down")
	}
}

// tick is one tick of serve while players still play; step waits for them.
func (h *harness) tick(t *testing.T, slug, want string) {
	t.Helper()
	h.server.tick(t.Context())
	if got := strings.TrimPrefix(fmt.Sprintf("%T", h.mission(t, slug).State), "engine."); got != want {
		t.Fatalf("after tick: got %s, want %s", got, want)
	}
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.NewTimer(tabReportWait)
	defer deadline.Stop()
	for !done() {
		select {
		case <-deadline.C:
			t.Fatalf("never happened: %s", what)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func waitsForItsWork(t *testing.T, h *harness) {
	t.Helper()
	eventually(t, "the run waits for its background work", func() bool {
		for _, held := range h.server.panes.all() {
			if _, waiting := held.turn.Load().state.(turnWaiting); waiting {
				return true
			}
		}
		return false
	})
}

func TestAPlayerWhoseWorkStillRunsIsNotStopped(t *testing.T) {
	h, viewer, tab := tabHarness(t)
	h.addMission(t, "digest")
	viewer.onOpen = func(request orca.OpenRequest) {
		tab.start(request)
		tab.reportCost("1.00")
		tab.endTurnWith(subagentsRunning)
	}
	h.tick(t, "digest", "Playing")
	waitsForItsWork(t, h)
	run := h.openRun(t, "digest")

	h.tick(t, "digest", "Waiting")
	h.tick(t, "digest", "Waiting")
	if got := h.mission(t, "digest").State.(engine.Waiting).Work.String(); got != "2 subagents" {
		t.Errorf("work: got %q", got)
	}
	if _, closed := viewer.counts(); closed != 0 || len(viewer.sent) != 0 {
		t.Fatalf("closed %d tabs, sent %d prompts; Claude must be left alone while its work runs", closed, len(viewer.sent))
	}
	if h.openRun(t, "digest") != run || len(h.server.running) != 1 {
		t.Error("the run stays open and keeps its slot")
	}

	if answer := tab.hook(turnStartedRequest{token: tab.token}); answer.Status != StatusOK {
		t.Fatalf("turn started: %s", answer.Message)
	}
	h.tick(t, "digest", "Playing")
	if h.openRun(t, "digest") != run {
		t.Error("waking starts no new run")
	}

	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}
	tab.reportCost("2.50")
	tab.endTurn()
	h.server.players.Wait()
	h.step(t, "WaitingCI")
	if spent := spentOn(t, h, "digest"); spent != "2.50" {
		t.Errorf("spend: got %s, want the cost of the whole run", spent)
	}
}

func TestAnOpenPullRequestGoesToCIWhateverStillRuns(t *testing.T) {
	h, viewer, tab := tabHarness(t)
	h.addMission(t, "digest")
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}
	viewer.onOpen = func(request orca.OpenRequest) {
		tab.start(request)
		tab.endTurnWith(engine.RunningWork{engine.WorkCommand})
	}
	h.step(t, "Playing")
	h.step(t, "WaitingCI")
}

func TestABugReportStopsAPlayerWhoseWorkStillRuns(t *testing.T) {
	h, viewer, tab := tabHarness(t)
	missionID := h.addMission(t, "broken")
	viewer.onOpen = func(request orca.OpenRequest) {
		tab.start(request)
		h.commit(t, sqlite.Batch{BugReports: []sqlite.BugReport{{ID: id.New[id.Request](), Mission: missionID, Run: h.openRun(t, "broken"), Body: text(t, "gh is not logged in"), At: time.Now()}}})
		tab.endTurnWith(subagentsRunning)
	}
	h.step(t, "Playing")
	h.step(t, "Stuck")
	if reason := h.mission(t, "broken").State.(engine.Stuck).Reason; fmt.Sprintf("%T", reason) != "engine.StuckBugReported" {
		t.Errorf("reason: got %#v", reason)
	}
}

func TestATurnWithNothingToShowIsToldOnceInItsTab(t *testing.T) {
	h, viewer, tab := tabHarness(t)
	h.addMission(t, "digest")
	viewer.onOpen = func(request orca.OpenRequest) {
		tab.start(request)
		tab.endTurn()
	}
	viewer.onSend = func(string) { tab.endTurn() }
	h.step(t, "Playing")
	h.step(t, "Playing")
	if opened, _ := viewer.counts(); opened != 1 || len(viewer.sent) != 1 || !strings.Contains(viewer.sent[0], "no open pull request") {
		t.Fatalf("%d tabs, prompts %q; want one reminder in the same tab", opened, viewer.sent)
	}
	h.step(t, "Stuck")
	if got := h.mission(t, "digest").State; got != (engine.Stuck{Reason: engine.StuckNoPullRequest{}}) {
		t.Errorf("got %#v", got)
	}
}

func TestAnUnreadablePullRequestIsAskedForAgain(t *testing.T) {
	h, viewer, tab := tabHarness(t)
	broken := brokenCI{fakeCI: h.ci, mended: make(chan struct{})}
	h.server.deps.CI = broken
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}
	h.addMission(t, "digest")
	viewer.onOpen = func(request orca.OpenRequest) {
		tab.start(request)
		tab.endTurnWith(subagentsRunning)
	}
	h.tick(t, "digest", "Playing")
	eventually(t, "the failed read is logged", func() bool { return strings.Contains(h.logs.String(), "gh is down") })
	h.tick(t, "digest", "Playing")
	close(broken.mended)
	tab.reportCost("0.10")
	h.step(t, "WaitingCI")
}

func TestAStoppedWaitingPlayerLosesItsTab(t *testing.T) {
	h, viewer, tab := tabHarness(t)
	h.addMission(t, "digest")
	viewer.onOpen = func(request orca.OpenRequest) {
		tab.start(request)
		tab.endTurnWith(subagentsRunning)
	}
	h.tick(t, "digest", "Playing")
	waitsForItsWork(t, h)
	h.tick(t, "digest", "Waiting")
	if answer := h.server.handleOwner(t.Context(), closeRequest{slug: h.mission(t, "digest").File.Slug, note: text(t, "dropped")}); answer.Status != StatusOK {
		t.Fatal(answer.Message)
	}
	h.server.players.Wait()
	h.tick(t, "digest", "Closed")
	if _, closed := viewer.counts(); closed != 1 {
		t.Errorf("closed %d tabs, want the waiting player's", closed)
	}
}

func TestParseWork(t *testing.T) {
	parsed, err := parseRequest(Request{Kind: KindTurnEnded, Token: "T", Work: []string{"subagent", "timer"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := parsed.(turnEndedRequest).work.String(); got != "1 subagent, 1 timer" {
		t.Errorf("got %q", got)
	}
	if _, err := parseRequest(Request{Kind: KindTurnStarted, Token: "T"}); err != nil {
		t.Error(err)
	}
	for name, raw := range map[string]Request{
		"unknown work": {Kind: KindTurnEnded, Token: "T", Work: []string{"coffee"}},
		"a flood":      {Kind: KindTurnEnded, Token: "T", Work: strings.Split(strings.Repeat("command,", 51), ",")[:51]},
		"no token":     {Kind: KindTurnStarted},
	} {
		if _, err := parseRequest(raw); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
