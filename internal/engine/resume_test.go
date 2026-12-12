package engine_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
)

func TestResumeRestartsAStuckPlayerAndSpendsALife(t *testing.T) {
	note, err := mission.ParseText("pkg-config and libssl-dev are installed")
	if err != nil {
		t.Fatal(err)
	}
	asked := engine.ResumeAsked{Session: session, Note: note}
	for _, reason := range []engine.StuckReason{engine.StuckBugReported{Request: request}, engine.StuckCrashed{}, engine.StuckBudgetSpent{}, engine.StuckNoPullRequest{}} {
		decision, err := engine.Decide(input(engine.Stuck{Reason: reason}, asked))
		if err != nil {
			t.Fatalf("%T: %v", reason, err)
		}
		if got := summary(decision); got != "Playing [ResumePlayer]" {
			t.Fatalf("%T: got %s", reason, got)
		}
		resume := decision.Actions[0].(engine.ResumePlayer)
		if resume.Session != session || resume.Message != (engine.SetupFixed{Note: note}) {
			t.Errorf("%T: resume %#v", reason, resume)
		}
		if decision.Lives != mustLives(1) {
			t.Errorf("%T: lives %v, want 1", reason, decision.Lives)
		}
	}
}

func TestResumeRefuses(t *testing.T) {
	asked := engine.ResumeAsked{Session: session}
	late := input(engine.Stuck{Reason: engine.StuckCrashed{}}, asked)
	late.Now = deadline.Time().Add(1)
	noLives := input(engine.Stuck{Reason: engine.StuckCrashed{}}, asked)
	noLives.Lives = mustLives(0)
	failedNoLives := input(engine.Failed{PR: pr, Unmet: unmet}, asked)
	failedNoLives.Lives = mustLives(0)
	cases := map[string]engine.Input{
		"not stuck":         input(engine.Playing{Session: session, Since: now}, asked),
		"won":               input(engine.Won{PR: pr, Head: headA}, asked),
		"stuck on deadline": input(engine.Stuck{Reason: engine.StuckDeadline{At: now}}, asked),
		"deadline passed":   late,
		"no lives left":     noLives,
		"failed, no lives":  failedNoLives,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			decision, err := engine.Decide(in)
			if _, typed := errors.AsType[*engine.NotResumableError](err); !typed {
				t.Fatalf("got %s, %v; want *engine.NotResumableError", summary(decision), err)
			}
		})
	}
}

func TestASpentBudgetStopsEveryNewRun(t *testing.T) {
	starts := map[string]engine.Input{
		"first player": input(engine.Queued{Since: now}, engine.SlotOpen{Session: session}),
		"CI red":       input(engine.WaitingCI{Session: session, PR: pr, Head: headA}, engine.CIRed{Head: headA, Log: engine.NewCILog("FAIL")}),
		"CI green":     input(engine.WaitingCI{Session: session, PR: pr, Head: headA}, engine.CIGreen{Head: headB}),
		"player lost":  input(engine.Playing{Session: session, Since: now}, engine.PlayerLost{}),
	}
	for name, in := range starts {
		t.Run(name, func(t *testing.T) {
			in.Left = mustUSD("0.99")
			decision, err := engine.Decide(in)
			if err != nil {
				t.Fatal(err)
			}
			stuck, isStuck := decision.State.(engine.Stuck)
			if _, spent := stuck.Reason.(engine.StuckBudgetSpent); !isStuck || !spent || len(decision.Actions) != 0 {
				t.Fatalf("got %s, want Stuck on budget with no actions", summary(decision))
			}
			if decision.Lives != in.Lives {
				t.Error("a spent budget must not cost a life")
			}
		})
	}
	waiting := input(engine.WaitingCI{Session: session, PR: pr, Head: headA}, engine.CIPending{})
	waiting.Left = mustUSD("0")
	if decision, err := engine.Decide(waiting); err != nil || summary(decision) != "WaitingCI []" {
		t.Fatalf("waiting costs nothing and must go on: %s, %v", summary(decision), err)
	}
}

func TestResumeNeedsBudgetLeft(t *testing.T) {
	in := input(engine.Stuck{Reason: engine.StuckBudgetSpent{}}, engine.ResumeAsked{Session: session})
	in.Left = mustUSD("0.50")
	if _, err := engine.Decide(in); err == nil || !strings.Contains(err.Error(), "--budget") {
		t.Fatalf("got %v, want a refusal that names --budget", err)
	}
	in.Left = mustUSD("1")
	if decision, err := engine.Decide(in); err != nil || summary(decision) != "Playing [ResumePlayer]" {
		t.Fatalf("got %s, %v", summary(decision), err)
	}
}

func TestDoneEndsAnyLiveMissionWithoutALife(t *testing.T) {
	asked := engine.DoneAsked{PR: pr, Head: headB}
	cases := map[string]struct {
		state engine.State
		want  string
	}{
		"queued":     {engine.Queued{Since: now}, "Won []"},
		"playing":    {engine.Playing{Session: session, Since: now}, "Won [StopPlayer]"},
		"waiting":    {engine.WaitingCI{Session: session, PR: pr, Head: headA}, "Won []"},
		"checkpoint": {engine.Checkpoint{Session: session, PR: pr, Head: headA}, "Won [StopCheckpoint]"},
		"stuck":      {engine.Stuck{Reason: engine.StuckDeadline{At: now}}, "Won []"},
		"failed":     {engine.Failed{PR: pr, Unmet: unmet}, "Won []"},
	}
	for name, tc := range cases {
		in := input(tc.state, asked)
		in.Deadline = mission.NewDeadline(now.Add(-time.Minute))
		in.Left = mustUSD("0")
		decision, err := engine.Decide(in)
		if err != nil || summary(decision) != tc.want || decision.Lives != in.Lives {
			t.Errorf("%s: got %s, %v; want %s with lives kept", name, summary(decision), err, tc.want)
		}
	}
	if _, err := engine.Decide(input(engine.Won{PR: pr, Head: headA}, asked)); !strings.Contains(fmt.Sprint(err), "already ended") {
		t.Errorf("won: got %v, want already ended", err)
	}
}

func TestResumeRetriesAFailedMissionWithTheLivesGiven(t *testing.T) {
	note, err := mission.ParseText("the checker judged a stale head")
	if err != nil {
		t.Fatal(err)
	}
	in := input(engine.Failed{PR: pr, Unmet: unmet}, engine.ResumeAsked{Session: session, Note: note})
	in.Lives = mustLives(1)
	decision, err := engine.Decide(in)
	if err != nil || summary(decision) != "Playing [ResumePlayer]" {
		t.Fatalf("got %s, %v", summary(decision), err)
	}
	resume := decision.Actions[0].(engine.ResumePlayer)
	retry, isRetry := resume.Message.(engine.RetryUnmet)
	if !isRetry || retry.Note != note || len(retry.Unmet) != 1 || retry.Unmet[0] != unmet[0] {
		t.Errorf("resume message %#v", resume.Message)
	}
	if decision.Lives != mustLives(0) {
		t.Errorf("lives %v, want 0 after using the one given", decision.Lives)
	}
	in.Lives = mustLives(0)
	if _, err := engine.Decide(in); !strings.Contains(fmt.Sprint(err), "--lives") {
		t.Errorf("got %v, want a refusal that names --lives", err)
	}
}
