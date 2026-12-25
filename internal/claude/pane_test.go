package claude_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func TestPaneInvocationRunsInteractiveWithHooksInsteadOfABudgetFlag(t *testing.T) {
	session := id.New[id.Session]()
	invocation, err := claude.PaneInvocation(claude.PaneRequest{
		Session: session, Start: claude.ResumeSession{}, Dir: "/work", Prompt: "-starts with a dash", Env: []string{"BEYOND_RUN_TOKEN=t"},
		Packs:  claude.Packs{PluginDirs: []string{"/a"}, Guidance: claude.GuidanceFile{Path: "/state/guidance.md"}},
		Beyond: "/usr/local/bin/beyond",
	})
	if err != nil {
		t.Fatal(err)
	}
	args := invocation.Args
	joined := strings.Join(args, " ")
	for _, want := range []string{"--resume " + session.String(), "--permission-mode bypassPermissions", "--plugin-dir /a", "--append-system-prompt-file /state/guidance.md"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in %s", want, joined)
		}
	}
	for _, forbidden := range []string{"--print", "--output-format", "--max-budget-usd"} {
		if slices.Contains(args, forbidden) {
			t.Errorf("an interactive player takes no %s: %s", forbidden, joined)
		}
	}
	if len(args) < 2 || args[len(args)-2] != "--" || args[len(args)-1] != "-starts with a dash" {
		t.Errorf("the prompt is the first message, after --: %q", args)
	}
	settings := args[slices.Index(args, "--settings")+1]
	var parsed struct {
		StatusLine struct {
			Command string `json:"command"`
		} `json:"statusLine"`
		Hooks struct {
			Stop []struct {
				Hooks []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"Stop"`
			UserPromptSubmit []struct {
				Hooks []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"UserPromptSubmit"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(settings), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.StatusLine.Command != "/usr/local/bin/beyond status-line" || parsed.Hooks.Stop[0].Hooks[0].Command != "/usr/local/bin/beyond turn-ended" {
		t.Errorf("settings: %s", settings)
	}
	if parsed.Hooks.UserPromptSubmit[0].Hooks[0].Command != "/usr/local/bin/beyond turn-started" {
		t.Errorf("Claude starts turns by itself, so a hook must report them: %s", settings)
	}
	if invocation.Dir != "/work" || invocation.Env[0] != "BEYOND_RUN_TOKEN=t" {
		t.Errorf("invocation: %#v", invocation)
	}
}

func TestPaneInvocationRefusesABeyondPathThatNeedsQuoting(t *testing.T) {
	for _, path := range []string{"beyond", "/opt/my tools/beyond", "/bin/beyond;rm"} {
		_, err := claude.PaneInvocation(claude.PaneRequest{Session: id.New[id.Session](), Start: claude.NewSession{}, Beyond: path})
		if _, typed := errors.AsType[*claude.RunError](err); !typed {
			t.Errorf("%q: got %v, want *claude.RunError", path, err)
		}
	}
}

func TestStatusCost(t *testing.T) {
	cases := map[string]string{
		`{"session_id":"x","cost":{"total_cost_usd":1.255,"total_duration_ms":5}}`: "1.26",
		`{"cost":{"total_cost_usd":0}}`:                                            "0.00",
	}
	for raw, want := range cases {
		got, err := claude.StatusCost([]byte(raw))
		if err != nil || got.String() != want {
			t.Errorf("%s: got %v, %v; want %s", raw, got, err, want)
		}
	}
	for _, raw := range []string{`{}`, `{"cost":{"total_cost_usd":-1}}`, `{"cost":{"total_cost_usd":"1"}}`, `not json`, `{"cost":{"total_cost_usd":1e9}}`} {
		if _, err := claude.StatusCost([]byte(raw)); !errors.Is(err, claude.ErrNoCost) {
			t.Errorf("%s: got %v, want ErrNoCost", raw, err)
		}
	}
}

func FuzzStatusCost(f *testing.F) {
	f.Add([]byte(`{"cost":{"total_cost_usd":1.255}}`))
	f.Add([]byte(`{"cost":{"total_cost_usd":1e400}}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		cost, err := claude.StatusCost(raw)
		if err == nil && cost.Cents() < 0 {
			t.Fatalf("negative cost %v from %q", cost, raw)
		}
	})
}

func TestTabRunReportsAQuitWithItsExit(t *testing.T) {
	var reported int
	end, err := claude.RunInTab(t.Context(), tabRequest(t, []string{"-c", "exit 3"}, func(pid int) error { reported = pid; return nil }))
	if err != nil {
		t.Fatal(err)
	}
	quit, isQuit := end.(claude.QuitByItself)
	if !isQuit || !strings.Contains(quit.Detail, "exit status 3") || reported == 0 {
		t.Fatalf("got %#v, reported pid %d", end, reported)
	}
}

func TestClosingTheTabStopsClaude(t *testing.T) {
	ctx, closeTab := context.WithCancel(t.Context())
	defer closeTab()
	var pid int
	request := tabRequest(t, []string{"-c", "trap 'exit 0' TERM; while :; do sleep 0.05; done"}, func(started int) error {
		pid = started
		closeTab()
		return nil
	})
	end, err := claude.RunInTab(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if _, closed := end.(claude.ClosedByOwner); !closed {
		t.Fatalf("got %#v, want ClosedByOwner", end)
	}
	if alive(pid) {
		t.Errorf("claude %d outlived its closed tab", pid)
	}
}

func TestAFailedStartReportStopsClaude(t *testing.T) {
	var pid int
	_, err := claude.RunInTab(t.Context(), tabRequest(t, []string{"-c", "exec sleep 300"}, func(started int) error {
		pid = started
		return errors.New("serve is gone")
	}))
	if _, typed := errors.AsType[*claude.RunError](err); !typed {
		t.Fatalf("got %v, want *claude.RunError", err)
	}
	if alive(pid) {
		t.Errorf("claude %d kept running without serve", pid)
	}
}

func tabRequest(t *testing.T, args []string, started func(int) error) claude.TabRequest {
	t.Helper()
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = null.Close() })
	return claude.TabRequest{Binary: "sh", Dir: t.TempDir(), Args: args, Env: []string{"PATH=" + os.Getenv("PATH")}, Stdin: null, Stdout: null, Stderr: null, Started: started}
}

// RunInTab waits for Claude, so a pid that still answers is a process it left behind.
func alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}
