package engine_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
)

var nothingToShow = engine.PlayerExited{Outcome: engine.Finished{}, PullRequest: engine.NoPullRequest{}}

func TestAPlayerWithRunningWorkWaitsAndWakes(t *testing.T) {
	decision, err := engine.Decide(input(engine.Playing{Session: session, Since: now.Add(-time.Hour)}, engine.PlayerWaiting{Work: work}))
	if err != nil {
		t.Fatal(err)
	}
	waiting := engine.Waiting{Session: session, Since: now, Work: work}
	if !reflect.DeepEqual(decision, engine.Decision{State: waiting}) {
		t.Fatalf("got %#v, want %#v and no action", decision, waiting)
	}
	woken, err := engine.Decide(input(waiting, engine.PlayerActive{}))
	if err != nil {
		t.Fatal(err)
	}
	if want := (engine.Playing{Session: session, Since: now}); !reflect.DeepEqual(woken, engine.Decision{State: want}) {
		t.Fatalf("got %#v, want %#v: Claude wakes by itself, so no run starts", woken, want)
	}
}

func TestATurnWithNothingToShowIsToldOnce(t *testing.T) {
	for name, state := range map[string]engine.State{
		"playing": engine.Playing{Session: session, Since: now},
		"waiting": engine.Waiting{Session: session, Since: now, Work: work},
	} {
		t.Run(name, func(t *testing.T) {
			in := input(state, nothingToShow)
			in.Starts = engine.RunStarts{{At: now, Cause: engine.SlotOpen{Session: session}}}
			decision, err := engine.Decide(in)
			if err != nil {
				t.Fatal(err)
			}
			want := engine.Decision{
				State:   engine.Playing{Session: session, Since: now},
				Actions: []engine.Action{engine.ResumePlayer{Session: session, Message: engine.PullRequestMissing{}}},
			}
			if !reflect.DeepEqual(decision, want) {
				t.Fatalf("got %#v, want %#v", decision, want)
			}

			in.Starts = append(engine.RunStarts{{At: now, Cause: nothingToShow}}, in.Starts...)
			again, err := engine.Decide(in)
			if err != nil {
				t.Fatal(err)
			}
			if again.State != (engine.Stuck{Reason: engine.StuckNoPullRequest{}}) || len(again.Actions) != 0 {
				t.Fatalf("got %s, want Stuck: it was told already", summary(again))
			}
		})
	}
}

func TestAnotherRunIsToldAgain(t *testing.T) {
	in := input(engine.Playing{Session: session, Since: now}, nothingToShow)
	in.Starts = engine.RunStarts{{At: now, Cause: engine.PlayerLost{}}, {At: now, Cause: nothingToShow}}
	decision, err := engine.Decide(in)
	if err != nil || summary(decision) != "Playing [ResumePlayer]" {
		t.Fatalf("got %s, %v; a run the engine started for another reason has not been told", summary(decision), err)
	}
}

func TestClosingAWaitingMissionStopsItsPlayer(t *testing.T) {
	in := input(engine.Waiting{Session: session, Since: now, Work: work}, engine.CloseAsked{Note: mission.Text{}})
	decision, err := engine.Decide(in)
	if err != nil || summary(decision) != "Closed [StopPlayer]" {
		t.Fatalf("got %s, %v", summary(decision), err)
	}
}

func TestRunningWorkIsCountedByKind(t *testing.T) {
	cases := map[string]engine.RunningWork{
		"":                                  nil,
		"1 command":                         {engine.WorkCommand},
		"2 subagents, 1 command":            work,
		"1 monitor, 2 timers, 1 other task": {engine.WorkTimer, engine.WorkOther, engine.WorkMonitor, engine.WorkTimer},
	}
	for want, running := range cases {
		if got := running.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		for _, kind := range running {
			if parsed, err := engine.ParseWorkKind(kind.String()); err != nil || parsed != kind {
				t.Errorf("%s: got %v, %v", kind, parsed, err)
			}
		}
	}
	if _, err := engine.ParseWorkKind("coffee"); err == nil {
		t.Error("an unknown kind must be refused")
	}
}
