package serve

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/dirusers"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func stuckOnABug(t *testing.T, h *harness, slug string) {
	t.Helper()
	missionID := h.addMission(t, slug)
	h.players.next = []func(claude.Invocation) claude.Result{func(invocation claude.Invocation) claude.Result {
		run := h.openRun(t, slug)
		h.commit(t, sqlite.Batch{BugReports: []sqlite.BugReport{{ID: id.New[id.Request](), Mission: missionID, Run: run, Body: text(t, "pkg-config is missing"), At: time.Now()}}})
		return finished(invocation)
	}}
	h.step(t, "Playing")
	h.step(t, "Stuck")
}

func resumeOf(t *testing.T, slug, note string) resumeRequest {
	t.Helper()
	parsed, err := mission.ParseSlug(slug)
	if err != nil {
		t.Fatal(err)
	}
	return resumeRequest{slug: parsed, note: text(t, note), budget: keepBudget{}, lives: keepLives{}}
}

func TestResumeReplaysTheSameSessionWithTheNote(t *testing.T) {
	h := newHarness(t, 1)
	stuckOnABug(t, h, "broken")
	before := h.mission(t, "broken").LivesLeft

	response := h.server.resume(t.Context(), resumeOf(t, "broken", "installed pkg-config and libssl-dev"))
	h.server.players.Wait()
	if response.Status != StatusOK {
		t.Fatalf("resume: %+v", response)
	}
	after := h.mission(t, "broken")
	if _, playing := after.State.(engine.Playing); !playing {
		t.Fatalf("state: got %T, want Playing", after.State)
	}
	if want, _ := mission.ParseLives(before.Int64() - 1); after.LivesLeft != want {
		t.Errorf("lives: got %s, want one fewer than %s", after.LivesLeft, before)
	}
	calls := h.players.calls()
	if len(calls) != 2 {
		t.Fatalf("got %d runs, want 2", len(calls))
	}
	first, second := calls[0], calls[1]
	if !has(second.Args, "--resume") || !strings.Contains(second.Prompt, "installed pkg-config and libssl-dev") {
		t.Errorf("resume must reuse the session and pass the note: %v", second.Args)
	}
	if !has(second.Args, sessionArg(first.Args)) {
		t.Errorf("resume must reuse session %s: %v", sessionArg(first.Args), second.Args)
	}
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}
	h.step(t, "WaitingCI")
}

func TestResumeRefusesABusyWorktree(t *testing.T) {
	h := newHarness(t, 1)
	stuckOnABug(t, h, "broken")
	h.folders.use = dirusers.UsedBy{PID: 71141, Command: "claude --resume 01a263f3"}

	response := h.server.resume(t.Context(), resumeOf(t, "broken", "fixed"))
	if response.Status != StatusErr || !strings.Contains(response.Message, "process 71141") {
		t.Fatalf("got %+v, want a refusal naming the process", response)
	}
	if _, stuck := h.mission(t, "broken").State.(engine.Stuck); !stuck {
		t.Fatal("a refused resume must leave the mission stuck")
	}
	if len(h.players.calls()) != 1 {
		t.Fatal("a refused resume must not start a player")
	}
}

func TestResumeRefusals(t *testing.T) {
	h := newHarness(t, 1)
	h.addMission(t, "queued")
	cases := map[string]resumeRequest{
		"unknown mission": resumeOf(t, "nope", "fixed"),
		"never played":    resumeOf(t, "queued", "fixed"),
	}
	for name, request := range cases {
		t.Run(name, func(t *testing.T) {
			if response := h.server.resume(t.Context(), request); response.Status != StatusErr {
				t.Fatalf("got %+v, want a refusal", response)
			}
		})
	}
}

func TestResumeWhileTheLoopIsBusyChangesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := New(Dependencies{})
		response := server.askLoop(t.Context(), resumeOf(t, "digest", "fixed"))
		if response.Status != StatusErr || !strings.Contains(response.Message, "busy") {
			t.Fatalf("got %+v, want busy", response)
		}
	})
}

func sessionArg(args []string) string {
	for index, arg := range args {
		if (arg == "--session-id" || arg == "--resume") && index+1 < len(args) {
			return args[index+1]
		}
	}
	return ""
}

func TestOnlyTheOwnerResumesOverTheSocket(t *testing.T) {
	h := newHarness(t, 1)
	stuckOnABug(t, h, "broken")
	socketPath := h.serveSocket(t)
	request := Request{Kind: KindResume, Slug: "broken", Note: "installed pkg-config"}
	client := startSandboxedClient(t, socketPath, request)
	if got := client.send(t); !strings.Contains(got, "players cannot resume missions") {
		t.Fatalf("got %q", got)
	}
	ctx, stop := context.WithCancel(t.Context())
	var loop sync.WaitGroup
	loop.Go(func() { _ = h.server.Run(ctx) })
	defer func() { stop(); loop.Wait() }()
	response, err := Send(t.Context(), socketPath, request)
	if err != nil || !strings.HasPrefix(response.Message, "resumed broken") {
		t.Fatalf("owner resume: %+v, %v", response, err)
	}
}

func failedAtTheCheckpoint(t *testing.T, h *harness, slug string) {
	t.Helper()
	h.addMission(t, slug)
	unmet := verdict(`[{"index":0,"verdict":"unmet","evidence":"no email"},{"index":1,"verdict":"met","evidence":"green"}]`)
	h.players.next = []func(claude.Invocation) claude.Result{finished, unmet, finished, unmet, finished, unmet}
	h.ci.pullRequest = engine.PullRequestOpened{PR: mustPR(t, 5), Head: sha("a")}
	h.ci.checks = github.CIPassed{Head: sha("a")}
	for range 3 {
		h.step(t, "Playing")
		h.step(t, "WaitingCI")
		h.step(t, "Checkpoint")
	}
	h.step(t, "Failed")
}

func TestResumeRetriesAFailedMissionWithMoreLives(t *testing.T) {
	h := newHarness(t, 1)
	failedAtTheCheckpoint(t, h, "digest")
	if response := h.server.resume(t.Context(), resumeOf(t, "digest", "the checker judged a stale head")); !strings.Contains(response.Message, "--lives") {
		t.Fatalf("got %+v, want a refusal that names --lives", response)
	}
	request := resumeOf(t, "digest", "the checker judged a stale head")
	request.lives = setLives{lives: mustLives(t, 2)}
	response := h.server.resume(t.Context(), request)
	h.server.players.Wait()
	if response.Status != StatusOK {
		t.Fatalf("resume: %+v", response)
	}
	after := h.mission(t, "digest")
	if _, playing := after.State.(engine.Playing); !playing || after.LivesLeft.String() != "1" {
		t.Fatalf("got %T with %s lives, want Playing with 1", after.State, after.LivesLeft)
	}
	calls := h.players.calls()
	last := calls[len(calls)-1]
	if !has(last.Args, "--resume") || !strings.Contains(last.Prompt, "- a digest is sent") || !strings.Contains(last.Prompt, "stale head") {
		t.Errorf("retry must resume the session with the unmet lines and the note:\n%s", last.Prompt)
	}
}

func TestResumeLivesMustRise(t *testing.T) {
	h := newHarness(t, 1)
	stuckOnABug(t, h, "broken")
	request := resumeOf(t, "broken", "fixed")
	request.lives = setLives{lives: h.mission(t, "broken").LivesLeft}
	if response := h.server.resume(t.Context(), request); !strings.Contains(response.Message, "more than") {
		t.Fatalf("got %+v, want a refusal", response)
	}
}

func mustLives(t *testing.T, count int64) mission.Lives {
	t.Helper()
	lives, err := mission.ParseLives(count)
	if err != nil {
		t.Fatal(err)
	}
	return lives
}
