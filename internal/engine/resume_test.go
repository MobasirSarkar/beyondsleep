package engine_test

import (
	"errors"
	"testing"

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
	cases := map[string]engine.Input{
		"not stuck":         input(engine.Playing{Session: session, Since: now}, asked),
		"won":               input(engine.Won{PR: pr, Head: headA}, asked),
		"stuck on deadline": input(engine.Stuck{Reason: engine.StuckDeadline{At: now}}, asked),
		"deadline passed":   late,
		"no lives left":     noLives,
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
