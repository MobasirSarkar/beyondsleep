package proc_test

import (
	"bufio"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

func shell(script string) proc.Request {
	return proc.Request{Binary: "/bin/sh", Args: []string{"-c", script}, Env: []string{"PATH=/usr/bin:/bin"}}
}

func TestOutput(t *testing.T) {
	out, err := proc.Output(t.Context(), shell("printf hello"))
	if err != nil || string(out) != "hello" {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestFailureCarriesStderr(t *testing.T) {
	_, err := proc.Output(t.Context(), shell("echo denied >&2; exit 3"))
	exit, typed := errors.AsType[*proc.ExitError](err)
	if !typed || !strings.Contains(exit.Stderr, "denied") {
		t.Fatalf("got %v", err)
	}
}

func TestOversizedOutputIsRefused(t *testing.T) {
	_, err := proc.Output(t.Context(), shell("head -c 9000000 /dev/zero"))
	if tooLarge, typed := errors.AsType[*proc.TooLargeError](err); !typed || tooLarge.Limit != 8<<20 {
		t.Fatalf("default limit: got %v", err)
	}
	request := shell("head -c 2000 /dev/zero")
	request.Limit = 1000
	_, err = proc.Output(t.Context(), request)
	if tooLarge, typed := errors.AsType[*proc.TooLargeError](err); !typed || tooLarge.Limit != 1000 {
		t.Fatalf("custom limit: got %v", err)
	}
	request.Limit = 2000
	if out, err := proc.Output(t.Context(), request); err != nil || len(out) != 2000 {
		t.Fatalf("output at the limit: %d bytes, %v", len(out), err)
	}
}

func TestCancelStopsTheProcess(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	began := time.Now()
	if _, err := proc.Output(ctx, shell("sleep 30 & sleep 30")); err == nil {
		t.Fatal("want an error")
	}
	if waited := time.Since(began); waited > 5*time.Second {
		t.Fatalf("cancel took %s", waited)
	}
}

func TestEnvIsOnlyTheAllowList(t *testing.T) {
	values := map[string]string{"HOME": "/home/u", "GITHUB_TOKEN": "secret", "AWS_SECRET_ACCESS_KEY": "secret"}
	env := proc.AllowedEnv(func(key string) (string, bool) { value, present := values[key]; return value, present })
	if len(env) != 1 || env[0] != "HOME=/home/u" {
		t.Fatalf("got %v", env)
	}
}

func TestEnvKeepsTheClaudeConfigDir(t *testing.T) {
	values := map[string]string{"CLAUDE_CONFIG_DIR": "/home/u/profile", "ANTHROPIC_API_KEY": "secret"}
	env := proc.AllowedEnv(func(key string) (string, bool) { value, present := values[key]; return value, present })
	if len(env) != 1 || env[0] != "CLAUDE_CONFIG_DIR=/home/u/profile" {
		t.Fatalf("got %v", env)
	}
}

func TestTabEnvAddsOnlyOrcaHookVariables(t *testing.T) {
	values := map[string]string{"HOME": "/home/u", "ORCA_AGENT_HOOK_PORT": "4100", "ORCA_PANE_KEY": "pane-1", "ORCA_SECRET": "x", "GITHUB_TOKEN": "secret"}
	lookup := func(key string) (string, bool) { value, present := values[key]; return value, present }
	got := strings.Join(proc.TabEnv(lookup), " ")
	if got != "HOME=/home/u ORCA_AGENT_HOOK_PORT=4100 ORCA_PANE_KEY=pane-1" {
		t.Fatalf("got %s", got)
	}
	if strings.Contains(strings.Join(proc.AllowedEnv(lookup), " "), "ORCA_") {
		t.Error("headless players and tools never get Orca's variables")
	}
}

func TestLinesArriveWhileTheProcessRuns(t *testing.T) {
	enough := errors.New("enough")
	began := time.Now()
	var got []string
	err := proc.Lines(t.Context(), shell("echo one; echo two; sleep 30 & sleep 30"), func(line []byte) error {
		got = append(got, string(line))
		if len(got) == 2 {
			return enough
		}
		return nil
	})
	if !errors.Is(err, enough) || strings.Join(got, " ") != "one two" || time.Since(began) > 5*time.Second {
		t.Fatalf("got %q after %s, %v", got, time.Since(began), err)
	}
}

func TestLinesReportsAFailureAndALineThatIsTooLong(t *testing.T) {
	ignore := func([]byte) error { return nil }
	if exit, typed := errors.AsType[*proc.ExitError](proc.Lines(t.Context(), shell("echo one; echo denied >&2; exit 3"), ignore)); !typed || exit.Stderr != "denied" {
		t.Fatalf("got %#v", exit)
	}
	request := shell("head -c 2000 /dev/zero; sleep 30")
	request.Limit = 1000
	if err := proc.Lines(t.Context(), request, ignore); !errors.Is(err, bufio.ErrTooLong) {
		t.Fatalf("got %v", err)
	}
}

func TestFailureKeepsStdout(t *testing.T) {
	_, err := proc.Output(t.Context(), shell(`echo SECRET_OUT | tr A-Z a-z; exit 1`))
	failed, isExit := errors.AsType[*proc.ExitError](err)
	if !isExit || string(failed.Stdout) != "secret_out\n" {
		t.Fatalf("got %#v", err)
	}
	if strings.Contains(failed.Error(), "secret_out") {
		t.Error("stdout stays out of the error text")
	}
}
