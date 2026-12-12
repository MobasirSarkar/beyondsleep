package claude_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

var fakeClaude string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "fakeclaude")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fakeClaude = filepath.Join(dir, "claude")
	build := exec.CommandContext(context.Background(), "go", "build", "-o", fakeClaude, "../../testdata/fakeclaude")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "build fakeclaude:", err)
		os.Exit(1)
	}
	code := leakcheck.Main(m)
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestFinishedRunReportsCost(t *testing.T) {
	result := run(t, "success", play(t, claude.NewSession{}))
	if _, finished := result.Exit.(claude.Finished); !finished {
		t.Fatalf("exit: got %#v, want Finished", result.Exit)
	}
	known, isKnown := result.Cost.(claude.KnownCost)
	if !isKnown || known.Total.String() != "1.26" {
		t.Fatalf("cost: got %#v, want 1.26", result.Cost)
	}
}

func TestExits(t *testing.T) {
	cases := map[string]string{
		"budget":             "claude.BudgetSpent",
		"crash":              "claude.Crashed",
		"exit-after-success": "claude.Crashed",
	}
	for mode, want := range cases {
		t.Run(mode, func(t *testing.T) {
			result := run(t, mode, play(t, claude.NewSession{}))
			if got := fmt.Sprintf("%T", result.Exit); got != want {
				t.Fatalf("got %s (%#v), want %s", got, result.Exit, want)
			}
		})
	}
}

func TestResultIsFoundWhenTypeIsNotTheFirstKey(t *testing.T) {
	result := run(t, "type-last", play(t, claude.NewSession{}))
	if _, finished := result.Exit.(claude.Finished); !finished {
		t.Fatalf("exit: got %#v, want Finished", result.Exit)
	}
	if known, isKnown := result.Cost.(claude.KnownCost); !isKnown || known.Total.String() != "1.26" {
		t.Fatalf("cost: got %#v", result.Cost)
	}
}

func TestLongEventLinesAndNoiseDoNotHideTheResult(t *testing.T) {
	result := run(t, "noisy", play(t, claude.NewSession{}))
	if _, finished := result.Exit.(claude.Finished); !finished {
		t.Fatalf("exit: got %#v, want Finished", result.Exit)
	}
	if known, isKnown := result.Cost.(claude.KnownCost); !isKnown || known.Total.String() != "1.26" {
		t.Fatalf("cost: got %#v", result.Cost)
	}
}

func TestOversizedResultLineIsACrashWithAReason(t *testing.T) {
	crashed, isCrash := run(t, "huge-result", play(t, claude.NewSession{})).Exit.(claude.Crashed)
	if !isCrash || !strings.Contains(crashed.Detail, "result line is over") {
		t.Fatalf("got %#v", crashed)
	}
}

func TestStderrTailKeepsOnlyTheEnd(t *testing.T) {
	crashed, isCrash := run(t, "stderr-flood", play(t, claude.NewSession{})).Exit.(claude.Crashed)
	if !isCrash || !strings.HasSuffix(crashed.Detail, "boom at the end") || len(crashed.Detail) > 9<<10 {
		t.Fatalf("got %d bytes ending %q", len(crashed.Detail), crashed.Detail[max(0, len(crashed.Detail)-40):])
	}
}

func TestCrashKeepsTheStderrTail(t *testing.T) {
	crashed, isCrash := run(t, "crash", play(t, claude.NewSession{})).Exit.(claude.Crashed)
	if !isCrash || !strings.Contains(crashed.Detail, "boom") {
		t.Fatalf("got %#v, want a crash with the stderr tail", crashed)
	}
}

func TestPromptGoesOnStdinAndEnvIsAllowListed(t *testing.T) {
	t.Setenv("BEYOND_TEST_SECRET", "do-not-leak")
	record := filepath.Join(t.TempDir(), "record")
	invocation := play(t, claude.ResumeSession{})
	invocation.Env = append(invocation.Env, "FAKECLAUDE_RECORD="+record)
	run(t, "success", invocation)

	recorded, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	args, rest, _ := strings.Cut(string(recorded), "\n--stdin--\n")
	stdin, env, _ := strings.Cut(rest, "\n--env--\n")
	if !strings.Contains(args, "--resume") || strings.Contains(args, "Goal:") {
		t.Errorf("arguments: %q", args)
	}
	if !strings.Contains(stdin, "Goal: ship the digest") {
		t.Errorf("stdin: %q", stdin)
	}
	if strings.Contains(env, "BEYOND_TEST_SECRET") {
		t.Error("an environment variable outside the allow-list reached the player")
	}
}

func TestCancelKillsEvenASetsidDaemon(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	invocation := play(t, claude.NewSession{})
	invocation.Env = append(invocation.Env, "FAKECLAUDE_CHILD_PID="+pidFile)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan claude.Result, 1)
	go func() {
		done <- runWith(t, ctx, "hang", invocation)
	}()
	childPID := waitForPID(t, pidFile)
	cancel()

	select {
	case result := <-done:
		if _, stopped := result.Exit.(claude.Stopped); !stopped {
			t.Fatalf("exit: got %#v, want Stopped", result.Exit)
		}
	case <-time.After(45 * time.Second):
		t.Fatal("run did not stop after cancel")
	}
	if state := processState(childPID); state != "gone" && state != "Z" {
		t.Fatalf("child %d is still running after cancel: state %s", childPID, state)
	}
}

func TestPlayInvocationRejectsAMissingSessionStart(t *testing.T) {
	_, err := claude.PlayInvocation(claude.PlayRequest{Session: id.New[id.Session](), Budget: budget(t)})
	if _, typed := errors.AsType[*claude.RunError](err); !typed {
		t.Fatalf("got %v, want *claude.RunError", err)
	}
}

func TestCheckpointInvocationIsReadOnly(t *testing.T) {
	invocation := claude.CheckpointInvocation(claude.CheckpointRequest{Session: id.New[id.Session](), Budget: budget(t)})
	joined := strings.Join(invocation.Args, " ")
	for _, want := range []string{"--permission-mode dontAsk", "--tools Read,Grep,Glob,Bash", "--json-schema", "--allowedTools Bash(gh pr diff *)", "--allowedTools Bash(gh run view *)"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %s", want, joined)
		}
	}
	for _, forbidden := range []string{"Edit", "Write", "auto", "bypassPermissions"} {
		if strings.Contains(joined, forbidden) {
			t.Errorf("checkpoint arguments allow %q: %s", forbidden, joined)
		}
	}
}

func TestVerdict(t *testing.T) {
	doneWhen := mission.DoneWhen{line(t, "digest sent"), line(t, "CI green")}
	cases := map[string]string{
		`{"lines":[{"index":0,"verdict":"met","evidence":"x"},{"index":1,"verdict":"met","evidence":"y"}]}`:   "claude.VerdictPassed",
		`{"lines":[{"index":0,"verdict":"met","evidence":"x"},{"index":1,"verdict":"unmet","evidence":"y"}]}`: "claude.VerdictFailed",
	}
	for raw, want := range cases {
		verdict, err := claude.ParseVerdict(run(t, "structured:"+raw, checkpoint(t)).Output, doneWhen)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%T", verdict); got != want {
			t.Errorf("%s: got %s, want %s", raw, got, want)
		}
	}
	failed, _ := claude.ParseVerdict(claude.StructuredOutput{JSON: []byte(`{"lines":[{"index":1,"verdict":"unmet","evidence":"no run\u202e"},{"index":0,"verdict":"met","evidence":"x"}]}`)}, doneWhen)
	goals := failed.(claude.VerdictFailed).Goals
	if unmet := goals.Unmet(); len(unmet) != 1 || unmet[0].String() != "CI green" {
		t.Errorf("unmet lines come from the mission, by index: got %v", unmet)
	}
	if len(goals) != 2 || goals[0].Goal.String() != "digest sent" || goals[1].Evidence.String() != "no run?" {
		t.Errorf("every goal keeps its line in mission order and its evidence made printable: got %+v", goals)
	}
	if _, met := goals[0].Result.(mission.GoalMet); !met {
		t.Errorf("goal 0: got %T, want mission.GoalMet", goals[0].Result)
	}
	rejected := []string{
		`{"lines":[{"index":0,"verdict":"met","evidence":"x"}]}`,
		`{"lines":[{"index":0,"verdict":"met","evidence":"x"},{"index":0,"verdict":"met","evidence":"x"}]}`,
		`{"lines":[{"index":0,"verdict":"met","evidence":"x"},{"index":5,"verdict":"met","evidence":"x"}]}`,
		`{"lines":[{"index":0,"verdict":"yes","evidence":"x"},{"index":1,"verdict":"met","evidence":"x"}]}`,
		`{"lines":[],"extra":true}`,
		`{"lines":[{"index":0,"verdict":"met","evidence":"x"},{"index":1,"verdict":"unverified","evidence":"gh pr checks denied"}]}`,
	}
	for _, raw := range rejected {
		if _, err := claude.ParseVerdict(claude.StructuredOutput{JSON: []byte(raw)}, doneWhen); err == nil {
			t.Errorf("%s: want an error", raw)
		}
	}
	if _, err := claude.ParseVerdict(claude.NoOutput{}, doneWhen); err == nil {
		t.Error("no output: want an error")
	}
}

func run(t *testing.T, mode string, invocation claude.Invocation) claude.Result {
	t.Helper()
	return runWith(t, t.Context(), mode, invocation)
}

func runWith(t *testing.T, ctx context.Context, mode string, invocation claude.Invocation) claude.Result {
	invocation.Env = append(invocation.Env, "FAKECLAUDE_MODE="+mode)
	runner := claude.NewRunner(fakeClaude, os.LookupEnv)
	result, err := runner.Run(ctx, invocation, func(sandbox.Namespace) {})
	if err != nil {
		t.Errorf("run: %v", err)
	}
	return result
}

func TestPlayRunsLoadPacks(t *testing.T) {
	invocation, err := claude.PlayInvocation(claude.PlayRequest{
		Session: id.New[id.Session](), Start: claude.NewSession{}, Budget: budget(t),
		Packs: claude.Packs{PluginDirs: []string{"/a", "/b"}, Guidance: claude.GuidanceFile{Path: "/state/guidance.md"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Join(invocation.Args, " ")
	for _, want := range []string{"--plugin-dir /a --plugin-dir /b", "--append-system-prompt-file /state/guidance.md"} {
		if !strings.Contains(args, want) {
			t.Errorf("missing %q in %s", want, args)
		}
	}
	if !strings.Contains(args, "--permission-mode bypassPermissions --permission-prompts none") {
		t.Errorf("players run unattended in bypass mode; hooks stay the limit: %s", args)
	}
	plain := strings.Join(play(t, claude.NewSession{}).Args, " ")
	if strings.Contains(plain, "--plugin-dir") || strings.Contains(plain, "--append-system-prompt-file") {
		t.Errorf("no packs must add no pack flags: %s", plain)
	}
}

func play(t *testing.T, start claude.SessionStart) claude.Invocation {
	t.Helper()
	invocation, err := claude.PlayInvocation(claude.PlayRequest{
		Session: id.New[id.Session](),
		Start:   start,
		Dir:     t.TempDir(),
		Prompt:  "Goal: ship the digest",
		Budget:  budget(t),
	})
	if err != nil {
		t.Fatal(err)
	}
	return invocation
}

func checkpoint(t *testing.T) claude.Invocation {
	t.Helper()
	return claude.CheckpointInvocation(claude.CheckpointRequest{Session: id.New[id.Session](), Dir: t.TempDir(), Prompt: "check", Budget: budget(t)})
}

func budget(t *testing.T) money.USD {
	t.Helper()
	usd, err := money.ParseUSD("5")
	if err != nil {
		t.Fatal(err)
	}
	return usd
}

func line(t *testing.T, raw string) mission.DoneWhenLine {
	t.Helper()
	parsed, err := mission.ParseDoneWhenLine(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func processState(pid int) string {
	for range 50 {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			return "gone"
		}
		fields := strings.Fields(string(raw)[strings.LastIndexByte(string(raw), ')')+1:])
		if fields[0] == "Z" {
			return "Z"
		}
		time.Sleep(100 * time.Millisecond)
	}
	return "running"
}

func waitForPID(t *testing.T, path string) int {
	t.Helper()
	for range 100 {
		raw, err := os.ReadFile(path)
		if err == nil && len(raw) > 0 {
			pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
			if err == nil {
				return pid
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the fake claude never started its child")
	return 0
}
