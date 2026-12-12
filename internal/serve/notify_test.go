package serve

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/notify"
)

type fakeNotifier struct {
	sent []notify.Notice
	err  error
}

func (f *fakeNotifier) Send(_ context.Context, notice notify.Notice) error {
	f.sent = append(f.sent, notice)
	return f.err
}

func TestEachStateChangeIsSentOnce(t *testing.T) {
	h := newHarness(t, 1)
	notifier := &fakeNotifier{}
	h.server.deps.Notifying = NotifyingWith{Notifier: notifier}
	h.addMission(t, "digest")
	h.players.next = []func(claude.Invocation) claude.Result{finished, verdict(`[{"index":0,"verdict":"met","evidence":"sent"},{"index":1,"verdict":"met","evidence":"green"}]`)}
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}

	h.step(t, "Playing")
	h.step(t, "WaitingCI")
	h.step(t, "WaitingCI")
	h.ci.checks = github.CIPassed{Head: sha("a")}
	h.step(t, "Checkpoint")
	h.step(t, "Won")

	var states []string
	for _, notice := range notifier.sent {
		if notice.Mission != "digest" {
			t.Errorf("notice for %q", notice.Mission)
		}
		states = append(states, notice.State)
	}
	if got := strings.Join(states, " "); got != "playing waiting_ci checkpoint won" {
		t.Fatalf("notices: got %q", got)
	}
	if last := notifier.sent[len(notifier.sent)-1]; !strings.Contains(last.Note, "Won") {
		t.Errorf("won note: %q", last.Note)
	}
}

func TestAFailedNotifyDoesNotStopTheMission(t *testing.T) {
	h := newHarness(t, 1)
	h.server.deps.Notifying = NotifyingWith{Notifier: &fakeNotifier{err: errors.New("orca is down")}}
	h.addMission(t, "digest")
	h.step(t, "Playing")
	if !strings.Contains(h.logs.String(), "orca is down") {
		t.Error("a failed notify must be logged")
	}
}
