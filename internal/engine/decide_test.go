package engine_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

var (
	now      = time.Date(2026, 12, 11, 2, 0, 0, 0, time.UTC)
	deadline = mission.NewDeadline(now.Add(5 * time.Hour))
	session  = id.New[id.Session]()
	request  = id.New[id.Request]()
	pr       = mustPR(7)
	headA    = mustSHA("a")
	headB    = mustSHA("b")
	unmet    = mission.DoneWhen{mustLine("a digest reaches the team")}
	missed   = mission.Goals{{Goal: unmet[0], Result: mission.GoalUnmet{}, Evidence: mission.NewEvidence("no email in the outbox")}}
)

func TestEveryStateAndObservationPair(t *testing.T) {
	states := []engine.State{
		engine.Queued{Since: now},
		engine.Playing{Session: session, Since: now},
		engine.WaitingCI{Session: session, PR: pr, Head: headA},
		engine.Checkpoint{Session: session, PR: pr, Head: headA},
		engine.Won{PR: pr, Head: headA},
		engine.Failed{PR: pr, Unmet: unmet},
		engine.Stuck{Reason: engine.StuckCrashed{}},
		engine.Resting{Session: session, Until: now.Add(time.Hour)},
		engine.Closed{},
	}
	observations := []engine.Observation{
		engine.SlotOpen{Session: session},
		engine.SlotsFull{},
		engine.PlayerActive{},
		engine.PlayerExited{Outcome: engine.Finished{}, PullRequest: engine.PullRequestOpened{PR: pr, Head: headA}},
		engine.CIPending{},
		engine.CIRed{Head: headA, Log: engine.NewCILog("FAIL")},
		engine.CIGreen{Head: headB},
		engine.CheckpointActive{},
		engine.CheckpointPassed{},
		engine.CheckpointFailed{Goals: missed},
		engine.PlayerLost{},
		engine.CheckpointLost{},
		engine.RestOver{},
		engine.StillResting{},
	}
	valid := map[string]string{
		"Queued+SlotOpen":             "Playing [StartPlayer]",
		"Queued+SlotsFull":            "Queued []",
		"Playing+PlayerActive":        "Playing []",
		"Playing+PlayerExited":        "WaitingCI []",
		"WaitingCI+CIPending":         "WaitingCI []",
		"WaitingCI+CIRed":             "Playing [ResumePlayer]",
		"WaitingCI+CIGreen":           "Checkpoint [StartCheckpoint]",
		"Checkpoint+CheckpointActive": "Checkpoint []",
		"Checkpoint+CheckpointPassed": "Won []",
		"Checkpoint+CheckpointFailed": "Playing [ResumePlayer]",
		"Playing+PlayerLost":          "Playing [ResumePlayer]",
		"Checkpoint+CheckpointLost":   "Checkpoint [StartCheckpoint]",
		"Checkpoint+CIPending":        "WaitingCI [StopCheckpoint]",
		"Checkpoint+CIRed":            "WaitingCI [StopCheckpoint]",
		"Checkpoint+CIGreen":          "WaitingCI [StopCheckpoint]",
		"Resting+RestOver":            "Playing [ResumePlayer]",
		"Resting+StillResting":        "Resting []",
	}

	for _, state := range states {
		for _, observation := range observations {
			pair := typeName(state) + "+" + typeName(observation)
			t.Run(pair, func(t *testing.T) {
				decision, err := engine.Decide(input(state, observation))
				want, listed := valid[pair]
				if !listed {
					if _, typed := errors.AsType[*engine.UnexpectedObservationError](err); !typed {
						t.Fatalf("got %s, %v; want *engine.UnexpectedObservationError", summary(decision), err)
					}
					return
				}
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got := summary(decision); got != want {
					t.Fatalf("got %s, want %s", got, want)
				}
			})
		}
	}
}

func TestPlayerExitOutcomes(t *testing.T) {
	cases := []struct {
		name    string
		exited  engine.PlayerExited
		wantNew engine.State
	}{
		{
			name:    "finished with a pull request",
			exited:  engine.PlayerExited{Outcome: engine.Finished{}, PullRequest: engine.PullRequestOpened{PR: pr, Head: headA}},
			wantNew: engine.WaitingCI{Session: session, PR: pr, Head: headA},
		},
		{
			name:    "finished without a pull request",
			exited:  engine.PlayerExited{Outcome: engine.Finished{}, PullRequest: engine.NoPullRequest{}},
			wantNew: engine.Stuck{Reason: engine.StuckNoPullRequest{}},
		},
		{
			name:    "crashed",
			exited:  engine.PlayerExited{Outcome: engine.Crashed{}, PullRequest: engine.NoPullRequest{}},
			wantNew: engine.Stuck{Reason: engine.StuckCrashed{}},
		},
		{
			name:    "budget spent",
			exited:  engine.PlayerExited{Outcome: engine.BudgetSpent{}, PullRequest: engine.NoPullRequest{}},
			wantNew: engine.Stuck{Reason: engine.StuckBudgetSpent{}},
		},
		{
			name:    "bug reported",
			exited:  engine.PlayerExited{Outcome: engine.BugReported{Request: request}, PullRequest: engine.NoPullRequest{}},
			wantNew: engine.Stuck{Reason: engine.StuckBugReported{Request: request}},
		},
		{
			name:    "usage limit",
			exited:  engine.PlayerExited{Outcome: engine.UsageLimited{Until: now.Add(time.Hour)}, PullRequest: engine.NoPullRequest{}},
			wantNew: engine.Resting{Session: session, Until: now.Add(time.Hour)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			decision, err := engine.Decide(input(engine.Playing{Session: session, Since: now}, tc.exited))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(decision.State, tc.wantNew) {
				t.Fatalf("got %#v, want %#v", decision.State, tc.wantNew)
			}
		})
	}
}

func TestMissingSubValuesAreErrorsNotGuesses(t *testing.T) {
	cases := map[string]engine.Observation{
		"nil outcome":      engine.PlayerExited{PullRequest: engine.NoPullRequest{}},
		"nil pull request": engine.PlayerExited{Outcome: engine.Finished{}},
		"nil observation":  nil,
	}
	for name, observation := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := engine.Decide(input(engine.Playing{Session: session, Since: now}, observation))
			if _, typed := errors.AsType[*engine.UnexpectedObservationError](err); !typed {
				t.Fatalf("got %v, want *engine.UnexpectedObservationError", err)
			}
		})
	}
}

func TestCIRedResumesTheSameSessionWithTheLog(t *testing.T) {
	log := engine.NewCILog("--- FAIL: TestDigest")
	decision, err := engine.Decide(input(
		engine.WaitingCI{Session: session, PR: pr, Head: headA},
		engine.CIRed{Head: headA, Log: log},
	))
	if err != nil {
		t.Fatal(err)
	}
	want := []engine.Action{engine.ResumePlayer{Session: session, Message: engine.CIFailed{Log: log}}}
	if !reflect.DeepEqual(decision.Actions, want) {
		t.Fatalf("got %#v, want %#v", decision.Actions, want)
	}
}

func TestCIGreenChecksTheNewHead(t *testing.T) {
	decision, err := engine.Decide(input(
		engine.WaitingCI{Session: session, PR: pr, Head: headA},
		engine.CIGreen{Head: headB},
	))
	if err != nil {
		t.Fatal(err)
	}
	if want := (engine.Checkpoint{Session: session, PR: pr, Head: headB}); decision.State != want {
		t.Fatalf("got %#v, want %#v", decision.State, want)
	}
}

func TestCheckpointFailureUsesLivesThenFails(t *testing.T) {
	lives := mustLives(1)
	failed := engine.CheckpointFailed{Goals: missed}
	checkpoint := engine.Checkpoint{Session: session, PR: pr, Head: headA}

	first, err := engine.Decide(engine.Input{State: checkpoint, Lives: lives, Deadline: deadline, Left: mustUSD("20"), Observation: failed, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if first.Lives.String() != "0" {
		t.Fatalf("lives after first failure: got %s, want 0", first.Lives)
	}
	if _, playing := first.State.(engine.Playing); !playing {
		t.Fatalf("after first failure: got %#v, want Playing", first.State)
	}

	second, err := engine.Decide(engine.Input{State: checkpoint, Lives: first.Lives, Deadline: deadline, Left: mustUSD("20"), Observation: failed, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(second.State, engine.Failed{PR: pr, Unmet: unmet}) {
		t.Fatalf("after second failure: got %#v, want Failed", second.State)
	}
}

func TestDeadlineStopsActiveMissionsOnly(t *testing.T) {
	passed := mission.NewDeadline(now.Add(-time.Minute))
	cases := []struct {
		state engine.State
		want  string
	}{
		{engine.Queued{Since: now}, "Stuck []"},
		{engine.Playing{Session: session, Since: now}, "Stuck [StopPlayer]"},
		{engine.WaitingCI{Session: session, PR: pr, Head: headA}, "Stuck []"},
		{engine.Checkpoint{Session: session, PR: pr, Head: headA}, "Stuck [StopCheckpoint]"},
		{engine.Won{PR: pr, Head: headA}, "Won []"},
		{engine.Failed{PR: pr, Unmet: unmet}, "Failed []"},
		{engine.Stuck{Reason: engine.StuckCrashed{}}, "Stuck []"},
		{engine.Resting{Session: session, Until: now}, "Stuck []"},
		{engine.Closed{}, "Closed []"},
	}
	for _, tc := range cases {
		t.Run(typeName(tc.state), func(t *testing.T) {
			decision, err := engine.Decide(engine.Input{State: tc.state, Lives: mustLives(2), Deadline: passed, Observation: engine.PlayerActive{}, Now: now})
			if err != nil {
				t.Fatal(err)
			}
			if got := summary(decision); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestMissingDeadlineIsAnError(t *testing.T) {
	_, err := engine.Decide(engine.Input{State: engine.Queued{Since: now}, Observation: engine.SlotsFull{}, Now: now})
	if _, typed := errors.AsType[*engine.MissingDeadlineError](err); !typed {
		t.Fatalf("got %v, want *engine.MissingDeadlineError", err)
	}
}

func TestNilStateIsAnError(t *testing.T) {
	_, err := engine.Decide(input(nil, engine.SlotsFull{}))
	if _, typed := errors.AsType[*engine.UnknownStateError](err); !typed {
		t.Fatalf("got %v, want *engine.UnknownStateError", err)
	}
}

func TestCILogKeepsTheTailOnARuneBoundary(t *testing.T) {
	raw := strings.Repeat("é", 10_000) + "FAIL"
	tail := engine.NewCILog(raw).String()
	if !strings.HasSuffix(tail, "FAIL") || len(tail) > 16<<10 {
		t.Fatalf("tail length %d, suffix %q", len(tail), tail[len(tail)-4:])
	}
	if !strings.HasPrefix(tail, "é") {
		t.Fatalf("tail starts inside a rune: %q", tail[:2])
	}
}

func input(state engine.State, observation engine.Observation) engine.Input {
	return engine.Input{State: state, Lives: mustLives(2), Deadline: deadline, Left: mustUSD("20"), Observation: observation, Now: now}
}

func summary(decision engine.Decision) string {
	actions := make([]string, 0, len(decision.Actions))
	for _, action := range decision.Actions {
		actions = append(actions, typeName(action))
	}
	return fmt.Sprintf("%s [%s]", typeName(decision.State), strings.Join(actions, " "))
}

func typeName(value any) string {
	if value == nil {
		return "nil"
	}
	return reflect.TypeOf(value).Name()
}

func mustPR(raw int64) repo.PRNumber {
	number, err := repo.ParsePRNumber(raw)
	if err != nil {
		panic(err)
	}
	return number
}

func mustSHA(char string) repo.CommitSHA {
	sha, err := repo.ParseCommitSHA(strings.Repeat(char, 40))
	if err != nil {
		panic(err)
	}
	return sha
}

func mustLine(raw string) mission.DoneWhenLine {
	line, err := mission.ParseDoneWhenLine(raw)
	if err != nil {
		panic(err)
	}
	return line
}

func mustLives(raw int64) mission.Lives {
	lives, err := mission.ParseLives(raw)
	if err != nil {
		panic(err)
	}
	return lives
}

func mustUSD(raw string) money.USD {
	usd, err := money.ParseCost(raw)
	if err != nil {
		panic(err)
	}
	return usd
}

func TestCheckpointHoldsOnlyWhileItsHeadStaysGreen(t *testing.T) {
	checking := engine.Checkpoint{Session: session, PR: pr, Head: headA}
	same, err := engine.Decide(input(checking, engine.CIGreen{Head: headA}))
	if err != nil || summary(same) != "Checkpoint []" {
		t.Fatalf("same green head: got %s, %v", summary(same), err)
	}
	moved, err := engine.Decide(input(checking, engine.CIGreen{Head: headB}))
	if err != nil {
		t.Fatal(err)
	}
	if want := (engine.WaitingCI{Session: session, PR: pr, Head: headB}); moved.State != want {
		t.Fatalf("moved head: got %#v, want %#v", moved.State, want)
	}
	if moved.Lives != mustLives(2) {
		t.Errorf("a moved head must not cost a life: lives %v", moved.Lives)
	}
}
