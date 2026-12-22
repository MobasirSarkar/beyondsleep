package serve

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

func (h *harness) tickOnce(t *testing.T) {
	t.Helper()
	h.server.tick(t.Context())
	h.server.players.Wait()
}

func stateOf(t *testing.T, h *harness, slug string) string {
	t.Helper()
	return strings.TrimPrefix(fmt.Sprintf("%T", h.mission(t, slug).State), "engine.")
}

func TestAMissionAfterAnotherStacksOnItsOpenPullRequestThenMovesOntoTheBase(t *testing.T) {
	h := newHarness(t, 2)
	h.addMission(t, "first")
	h.addMissionAfter(t, "second", "after: [first]")
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}

	h.tickOnce(t)
	if got := stateOf(t, h, "second"); got != "Queued" {
		t.Fatalf("second: got %s, want Queued while first is not won", got)
	}
	if calls := h.players.calls(); len(calls) != 1 {
		t.Fatalf("got %d runs, want only first's: a waiting mission takes no slot", len(calls))
	}
	h.tickOnce(t)
	h.ci.checks = github.CIPassed{Head: sha("a")}
	h.tickOnce(t)
	if got := stateOf(t, h, "first"); got != "Won" {
		t.Fatalf("first: got %s, want Won", got)
	}

	stacked := mustBranch(t, "beyond/first")
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 6), Head: sha("b")}
	h.ci.bases = map[repo.PRNumber]repo.Branch{mustPR(t, 6): stacked}
	h.ci.checks = github.CIPassed{Head: sha("b")}
	h.tickOnce(t)
	calls := h.players.calls()
	if got := stateOf(t, h, "second"); got != "Playing" && got != "WaitingCI" {
		t.Fatalf("second: got %s, want it started once first won", got)
	}
	if last := calls[len(calls)-1]; !strings.Contains(last.Prompt, "against beyond/first") {
		t.Fatalf("second must open its pull request against first's branch:\n%s", last.Prompt)
	}

	for range 2 {
		h.tickOnce(t)
	}
	if got := stateOf(t, h, "second"); got != "WaitingCI" {
		t.Fatalf("second: got %s, want WaitingCI: a green PR on an open parent cannot merge yet", got)
	}

	h.ci.prState = github.PRMerged{Branch: stacked, Head: sha("a")}
	h.players.next = []func(claude.Invocation) claude.Result{finished}
	h.tickOnce(t)
	calls = h.players.calls()
	restack := calls[len(calls)-1]
	if !has(restack.Args, "--resume") || !strings.Contains(restack.Prompt, "git rebase --onto origin/main "+strings.Repeat("a", 40)) || !strings.Contains(restack.Prompt, "gh pr edit 6 --base main") {
		t.Fatalf("the parent's merge must resume the player to restack:\n%s", restack.Prompt)
	}

	h.ci.bases = nil
	for range 2 {
		h.tickOnce(t)
	}
	if won, isWon := h.mission(t, "second").State.(engine.Won); !isWon || won.PR != mustPR(t, 6) {
		t.Fatalf("second: got %#v, want Won once green on main", h.mission(t, "second").State)
	}
}

func TestTwoOpenParentsWait(t *testing.T) {
	h := newHarness(t, 3)
	h.addMission(t, "first")
	h.addMission(t, "other")
	h.addMissionAfter(t, "second", "after: [first, other]")
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}
	h.ci.checks = github.CIPassed{Head: sha("a")}
	for range 4 {
		h.tickOnce(t)
	}
	if stateOf(t, h, "first") != "Won" || stateOf(t, h, "other") != "Won" {
		t.Fatalf("parents: %s, %s; want both won", stateOf(t, h, "first"), stateOf(t, h, "other"))
	}
	if got := stateOf(t, h, "second"); got != "Queued" {
		t.Fatalf("second: got %s, want Queued: a branch has one base", got)
	}
	h.ci.prState = github.PRMerged{Branch: mustBranch(t, "beyond/first"), Head: sha("a")}
	h.tickOnce(t)
	if got := stateOf(t, h, "second"); got == "Queued" {
		t.Fatal("second must start once its parents merged")
	}
	calls := h.players.calls()
	if last := calls[len(calls)-1]; !strings.Contains(last.Prompt, "against main") {
		t.Fatalf("with every parent merged, second starts from its own base:\n%s", last.Prompt)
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
