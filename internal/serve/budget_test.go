package serve

import (
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

func costing(raw string) func(claude.Invocation) claude.Result {
	return func(claude.Invocation) claude.Result {
		cost, err := money.ParseCost(raw)
		if err != nil {
			panic(err)
		}
		return claude.Result{Exit: claude.Finished{}, Cost: claude.KnownCost{Total: cost}}
	}
}

func budgetArg(args []string) string {
	for index, arg := range args {
		if arg == "--max-budget-usd" && index+1 < len(args) {
			return args[index+1]
		}
	}
	return ""
}

func spendToStuck(t *testing.T, h *harness) {
	t.Helper()
	h.addMission(t, "digest")
	h.players.next = []func(claude.Invocation) claude.Result{costing("15"), costing("4.50")}
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}
	h.step(t, "Playing")
	h.step(t, "WaitingCI")
	h.ci.checks = github.CIFailed{Head: sha("a"), Checks: []github.FailedCheck{{Name: "test"}}}
	h.step(t, "Playing")
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("b")}
	h.step(t, "WaitingCI")
	h.ci.checks = github.CIFailed{Head: sha("b"), Checks: []github.FailedCheck{{Name: "test"}}}
	h.step(t, "Stuck")
}

func TestTheBudgetIsATotalForEveryRunOfAMission(t *testing.T) {
	h := newHarness(t, 1)
	spendToStuck(t, h)
	calls := h.players.calls()
	if len(calls) != 2 {
		t.Fatalf("got %d runs, want 2: the third would start with $0.50 left", len(calls))
	}
	if got := budgetArg(calls[0].Args); got != "20.00" {
		t.Errorf("first run budget: got %s, want 20.00", got)
	}
	if got := budgetArg(calls[1].Args); got != "5.00" {
		t.Errorf("resume after CI red: got %s, want what is left, 5.00", got)
	}
	for index, want := range []string{"$20.00 left", "$5.00 left"} {
		if !strings.Contains(calls[index].Prompt, want) || !strings.Contains(calls[index].Prompt, "always before you stop") {
			t.Errorf("run %d prompt must say %s and to push before stopping", index, want)
		}
	}
	stuck := h.mission(t, "digest").State.(engine.Stuck)
	if _, spent := stuck.Reason.(engine.StuckBudgetSpent); !spent {
		t.Fatalf("reason: got %#v, want StuckBudgetSpent", stuck.Reason)
	}
}

func TestResumeCanRaiseTheBudget(t *testing.T) {
	h := newHarness(t, 1)
	spendToStuck(t, h)
	request := resumeOf(t, "digest", "raised the budget for the rest")
	if response := h.server.resume(t.Context(), request); !strings.Contains(response.Message, "--budget") {
		t.Fatalf("got %+v, want a refusal that names --budget", response)
	}
	for _, low := range []string{"20", "10"} {
		total, _ := money.ParseUSD(low)
		request.budget = raiseBudget{total: total}
		if response := h.server.resume(t.Context(), request); response.Status != StatusErr {
			t.Fatalf("--budget %s: got %+v, want a refusal", low, response)
		}
	}
	total, _ := money.ParseUSD("40")
	request.budget = raiseBudget{total: total}
	response := h.server.resume(t.Context(), request)
	h.server.players.Wait()
	if response.Status != StatusOK || !strings.Contains(response.Message, "$20.50 of $40.00 left") {
		t.Fatalf("got %+v", response)
	}
	if got := h.mission(t, "digest").File.Budget.String(); got != "40.00" {
		t.Errorf("stored budget: got %s, want 40.00", got)
	}
	calls := h.players.calls()
	if got := budgetArg(calls[len(calls)-1].Args); got != "20.50" {
		t.Errorf("resumed run budget: got %s, want 20.50", got)
	}
}
