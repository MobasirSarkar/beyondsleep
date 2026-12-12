package serve

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/orca"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

const testBeyond = "/usr/local/bin/beyond"

// fakeTab plays beyond player and Claude's hooks against the server, the way
// the real ones reach it over the socket: beyond player as the owner, the
// hooks from Claude's namespace. Claude is a real sandboxed child, so serve
// checks its parent and namespace as it does on the arena.
type fakeTab struct {
	t      *testing.T
	server *Server
	lock   sync.Mutex
	starts []Response
	token  RunToken
	player playerCaller
}

func tabHarness(t *testing.T) (*harness, *fakeViewer, *fakeTab) {
	t.Helper()
	viewer := &fakeViewer{}
	h, runs := watchedHarness(t, viewer)
	h.server.deps.Watching = WatchingIn{Viewer: viewer, Runs: runs, Players: PlayersInTab{Beyond: testBeyond}}
	return h, viewer, &fakeTab{t: t, server: h.server}
}

// start runs beyond player in a newly opened tab and returns the hooks' caller.
func (f *fakeTab) start(request orca.OpenRequest) {
	command, isPlayer := request.Command.(orca.RunPlayer)
	if !isPlayer {
		return
	}
	token := ParseRunToken(command.Token)
	owner := f.owner()
	started := f.server.route(f.t.Context(), playerStartRequest{token: token}, owner)
	if started.Status != StatusOK {
		f.t.Errorf("player start: %s", started.Message)
		return
	}
	claudeProcess := exec.CommandContext(f.t.Context(), "sleep", "60")
	claudeProcess.SysProcAttr = sandbox.PaneAttr()
	if err := claudeProcess.Start(); err != nil {
		f.t.Error(err)
		return
	}
	f.t.Cleanup(func() { _ = claudeProcess.Process.Kill(); _ = claudeProcess.Wait() })
	namespace, err := sandbox.Of(claudeProcess.Process.Pid)
	if err != nil {
		f.t.Error(err)
		return
	}
	if running := f.server.route(f.t.Context(), playerRunningRequest{token: token, pid: claudeProcess.Process.Pid}, owner); running.Status != StatusOK {
		f.t.Errorf("player running: %s", running.Message)
		return
	}
	f.lock.Lock()
	defer f.lock.Unlock()
	f.starts = append(f.starts, started)
	f.token, f.player = token, playerCaller{namespace: namespace}
}

func (f *fakeTab) hook(request socketRequest) Response {
	return f.server.route(f.t.Context(), request, f.player)
}

func (f *fakeTab) owner() ownerCaller {
	self, err := sandbox.Self()
	if err != nil {
		f.t.Fatal(err)
	}
	return ownerCaller{pid: os.Getpid(), namespace: self}
}

func (f *fakeTab) reportCost(raw string) {
	cost, err := money.ParseCost(raw)
	if err != nil {
		f.t.Error(err)
		return
	}
	if answer := f.hook(costRequest{token: f.token, cost: cost}); answer.Status != StatusOK {
		f.t.Errorf("cost: %s", answer.Message)
	}
}

func (f *fakeTab) endTurn() {
	if answer := f.hook(turnEndedRequest{token: f.token}); answer.Status != StatusOK {
		f.t.Errorf("turn ended: %s", answer.Message)
	}
}

func (f *fakeTab) startedArgs(index int) []string {
	f.lock.Lock()
	defer f.lock.Unlock()
	return f.starts[index].Args
}

func spentOn(t *testing.T, h *harness, slug string) string {
	t.Helper()
	spent, err := h.store.MissionSpend(t.Context(), h.mission(t, slug).ID)
	if err != nil {
		t.Fatal(err)
	}
	return spent.String()
}

func TestATabPlayerTakesItsTurnsInOneTab(t *testing.T) {
	h, viewer, tab := tabHarness(t)
	h.addMission(t, "digest")
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}
	viewer.onOpen = func(request orca.OpenRequest) {
		tab.start(request)
		tab.reportCost("1.50")
		tab.endTurn()
	}
	viewer.onSend = func(string) {
		tab.reportCost("2.25")
		tab.endTurn()
	}
	h.step(t, "Playing")

	if len(h.players.calls()) != 0 {
		t.Fatalf("a tab player must not also run headless: %d runs", len(h.players.calls()))
	}
	command, isPlayer := viewer.opened[0].Command.(orca.RunPlayer)
	if !isPlayer || command.Socket != "/tmp/beyond.sock" || viewer.opened[0].Title != "Mission: digest" {
		t.Fatalf("open request: %#v", viewer.opened[0])
	}
	args := strings.Join(tab.startedArgs(0), " ")
	if !strings.Contains(args, "--session-id") || strings.Contains(args, "--print") || !strings.Contains(args, testBeyond+" turn-ended") {
		t.Errorf("beyond player got: %s", args)
	}
	if _, closed := viewer.counts(); closed != 0 {
		t.Error("a finished turn leaves Claude open in its tab")
	}

	h.step(t, "WaitingCI")
	h.ci.checks = github.CIFailed{Head: sha("a"), Checks: []github.FailedCheck{{Name: "test", RunID: github.ActionsRun{Number: "9"}}}}
	h.ci.log = "--- FAIL: TestDigest\x1b[201~\x1b[2J"
	h.step(t, "Playing")
	if opened, _ := viewer.counts(); opened != 1 || len(viewer.sent) != 1 {
		t.Fatalf("CI red must resume in the same tab: %d tabs, %d prompts", opened, len(viewer.sent))
	}
	if !strings.Contains(viewer.sent[0], "--- FAIL: TestDigest") || strings.ContainsRune(viewer.sent[0], '\x1b') {
		t.Errorf("the resume prompt carries the log without control characters: %q", viewer.sent[0])
	}

	h.step(t, "WaitingCI")
	if spent := spentOn(t, h, "digest"); spent != "2.25" {
		t.Errorf("spend: got %s, want each turn's share of the session cost to add up to 2.25", spent)
	}
	h.ci.checks = github.CIPassed{Head: sha("b")}
	h.players.next = []func(claude.Invocation) claude.Result{verdict(`[{"index":0,"verdict":"met","evidence":"sent"},{"index":1,"verdict":"met","evidence":"green"}]`)}
	h.step(t, "Checkpoint")
	if call := h.players.calls(); len(call) != 1 || !has(call[0].Args, "--json-schema") {
		t.Fatalf("the final check stays headless: %v", call)
	}
	h.step(t, "Won")
	h.step(t, "Won")
	if _, closed := viewer.counts(); closed != 2 {
		t.Errorf("closed %d tabs; want the check's log tab and the player's tab once the mission is won", closed)
	}
}

func TestATabPlayerIsStoppedAtItsBudget(t *testing.T) {
	h, viewer, tab := tabHarness(t)
	h.addMission(t, "digest")
	viewer.onOpen = func(request orca.OpenRequest) {
		tab.start(request)
		tab.reportCost("5")
		tab.reportCost("20.01")
	}
	h.step(t, "Playing")
	if _, closed := viewer.counts(); closed != 1 {
		t.Fatalf("closed %d tabs; serve must close the tab when the cost reaches the budget", closed)
	}
	h.step(t, "Stuck")
	if reason := h.mission(t, "digest").State.(engine.Stuck).Reason; reason != (engine.StuckBudgetSpent{}) {
		t.Errorf("reason: got %#v", reason)
	}
	if spent := spentOn(t, h, "digest"); spent != "20.01" {
		t.Errorf("spend: got %s", spent)
	}
}

func TestClosingATabResumesThePlayerInANewTab(t *testing.T) {
	h, viewer, tab := tabHarness(t)
	h.addMission(t, "digest")
	opens := 0
	viewer.onOpen = func(request orca.OpenRequest) {
		opens++
		tab.start(request)
		if opens == 1 {
			tab.reportCost("0.40")
			if answer := tab.server.route(t.Context(), tabClosedRequest{token: tab.token}, tab.owner()); answer.Status != StatusOK {
				t.Errorf("tab closed: %s", answer.Message)
			}
			return
		}
		tab.endTurn()
	}
	h.step(t, "Playing")
	h.step(t, "Playing")

	if opened, _ := viewer.counts(); opened != 2 {
		t.Fatalf("opened %d tabs, want a new one after the first was closed", opened)
	}
	first, second := tab.startedArgs(0), tab.startedArgs(1)
	session := first[slices.Index(first, "--session-id")+1]
	if !slices.Contains(second, "--resume") || !slices.Contains(second, session) {
		t.Errorf("the new tab resumes the same session: %v", second)
	}
	if spent := spentOn(t, h, "digest"); spent != "0.40" {
		t.Errorf("spend: got %s; a closed tab's cost still counts", spent)
	}
}

func TestATabThatCannotOpenPlaysHeadless(t *testing.T) {
	h, viewer, _ := tabHarness(t)
	viewer.fail = errors.New("orca is down")
	h.addMission(t, "digest")
	h.step(t, "Playing")
	calls := h.players.calls()
	if len(calls) != 1 || !has(calls[0].Args, "--print") {
		t.Fatalf("the player must still run: %v", calls)
	}
	if !strings.Contains(h.logs.String(), "playing headless instead") {
		t.Errorf("log: %s", h.logs.String())
	}
	if len(h.server.panes.all()) != 0 {
		t.Error("a tab that never opened keeps no pane")
	}
}

func TestPlayerRequestsAreCheckedByCallerAndToken(t *testing.T) {
	h, viewer, tab := tabHarness(t)
	h.addMission(t, "digest")
	h.players.block = make(chan struct{})
	var stranger, owner, unknownToken, second, notChild Response
	viewer.onOpen = func(request orca.OpenRequest) {
		token := ParseRunToken(request.Command.(orca.RunPlayer).Token)
		owner = tab.server.route(t.Context(), turnEndedRequest{token: token}, tab.owner())
		stranger = tab.server.route(t.Context(), playerStartRequest{token: token}, playerCaller{})
		tab.start(request)
		second = tab.server.route(t.Context(), playerStartRequest{token: token}, tab.owner())
		notChild = tab.server.route(t.Context(), playerRunningRequest{token: token, pid: 1}, tab.owner())
		unknownToken = tab.server.route(t.Context(), turnEndedRequest{token: ParseRunToken("guess")}, tab.player)
		if wrong := tab.server.route(t.Context(), turnEndedRequest{token: token}, playerCaller{}); wrong.Status == StatusOK {
			t.Error("a hook from another namespace must be refused")
		}
		tab.endTurn()
	}
	h.step(t, "Playing")
	for name, answer := range map[string]Response{"owner hook": owner, "player start from a player": stranger, "second start": second, "claimed pid": notChild, "unknown token": unknownToken} {
		if answer.Status != StatusErr {
			t.Errorf("%s: got %#v, want a refusal", name, answer)
		}
	}
}

func TestALongPromptGoesToAFileInTheWorktree(t *testing.T) {
	dir := t.TempDir()
	long := strings.Repeat("x", maxSentBytes) + "\x07end"
	sent, err := sendable(dir, long)
	if err != nil {
		t.Fatal(err)
	}
	if len(sent) > maxSentBytes || !strings.Contains(sent, messageFile) {
		t.Fatalf("sent %d bytes: %.80q", len(sent), sent)
	}
	written, err := os.ReadFile(dir + "/" + messageFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(written), "?end") {
		t.Errorf("the file holds the whole message without control characters: %q", written[len(written)-8:])
	}
	short, err := sendable(dir, "fix CI")
	if err != nil || short != "fix CI" {
		t.Errorf("got %q, %v", short, err)
	}
}

func TestParsePlayerRequests(t *testing.T) {
	good := []Request{
		{Kind: KindPlayerStart, Token: "T"},
		{Kind: KindPlayerRunning, Token: "T", PID: 42},
		{Kind: KindTurnEnded, Token: "T"},
		{Kind: KindCost, Token: "T", Cost: "0"},
		{Kind: KindTabClosed, Token: "T"},
		{Kind: KindPlayerQuit, Token: "T", Note: "claude quit with exit status 1"},
	}
	for _, raw := range good {
		if _, err := parseRequest(raw); err != nil {
			t.Errorf("%#v: %v", raw, err)
		}
	}
	bad := []Request{
		{Kind: KindTurnEnded},
		{Kind: KindPlayerRunning, Token: "T"},
		{Kind: KindPlayerRunning, Token: "T", PID: 1 << 40},
		{Kind: KindCost, Token: "T", Cost: "-1"},
		{Kind: KindCost, Token: "T", Cost: "1.234"},
	}
	for _, raw := range bad {
		if _, err := parseRequest(raw); err == nil {
			t.Errorf("%#v: want an error", raw)
		}
	}
}

func TestStoppingServeClosesIdleTabs(t *testing.T) {
	h, viewer, tab := tabHarness(t)
	h.addMission(t, "digest")
	viewer.onOpen = func(request orca.OpenRequest) {
		tab.start(request)
		tab.endTurn()
	}
	h.step(t, "Playing")
	if _, closed := viewer.counts(); closed != 0 {
		t.Fatal("a finished turn leaves its tab open")
	}
	if err := h.server.shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, closed := viewer.counts(); closed != 1 || len(h.server.panes.all()) != 0 {
		t.Errorf("closed %d; serve must close every player tab when it stops", closed)
	}
}
