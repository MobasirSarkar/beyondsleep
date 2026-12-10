//go:build linux

package claude

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/proc"
	"github.com/MobasirSarkar/beyondsleep/internal/sandbox"
)

type Runner struct {
	binary string
	env    []string
}

type Invocation struct {
	Dir    string
	Args   []string
	Prompt string
	Env    []string
}

type RunError struct {
	Stage string
	Err   error
}

func (e *RunError) Error() string {
	return fmt.Sprintf("claude: %s: %v", e.Stage, e.Err)
}

func (e *RunError) Unwrap() error {
	return e.Err
}

const (
	stopGrace       = 30 * time.Second
	maxLineBytes    = 4 << 20
	stderrTailBytes = 8 << 10
)

func NewRunner(binary string, lookup func(string) (string, bool)) *Runner {
	return &Runner{binary: binary, env: proc.AllowedEnv(lookup)}
}

func (r *Runner) Run(ctx context.Context, invocation Invocation, started func(sandbox.Namespace)) (Result, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cmd := r.command(ctx, invocation)
	stderr := &tail{limit: stderrTailBytes}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, &RunError{Stage: "stdout", Err: err}
	}
	if err := cmd.Start(); err != nil {
		return Result{}, &RunError{Stage: "start", Err: err}
	}
	namespace, err := sandbox.Of(cmd.Process.Pid)
	if err != nil {
		_ = cmd.Process.Kill()
		_, _ = io.Copy(io.Discard, stdout)
		return Result{}, errors.Join(&RunError{Stage: "sandbox", Err: err}, cmd.Wait())
	}
	started(namespace)
	result, readErr := readResult(stdout)
	waitErr := cmd.Wait()
	return classify(ctx, result, errors.Join(readErr, waitErr), stderr.String())
}

func (r *Runner) command(ctx context.Context, invocation Invocation) *exec.Cmd {
	cmd := exec.CommandContext(ctx, r.binary, invocation.Args...)
	cmd.Dir = invocation.Dir
	cmd.Env = append(append([]string(nil), r.env...), invocation.Env...)
	cmd.Stdin = strings.NewReader(invocation.Prompt)
	cmd.SysProcAttr = sandbox.Attr()
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = stopGrace
	return cmd
}

func readResult(stdout io.Reader) (Result, error) {
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64<<10), maxLineBytes)
	found := Result{Exit: Crashed{Detail: "claude printed no result"}, Cost: UnknownCost{}, Output: NoOutput{}}
	for scanner.Scan() {
		line := scanner.Bytes()
		if !isResultLine(line) {
			continue
		}
		parsed, err := parseResultLine(line)
		if err != nil {
			return found, &RunError{Stage: "parse result", Err: err}
		}
		found = parsed
	}
	if err := scanner.Err(); err != nil {
		_, _ = io.Copy(io.Discard, stdout)
		return found, &RunError{Stage: "read output", Err: err}
	}
	return found, nil
}

func classify(ctx context.Context, result Result, err error, stderr string) (Result, error) {
	if ctx.Err() != nil {
		return Result{Exit: Stopped{}, Cost: result.Cost, Output: NoOutput{}}, nil
	}
	if _, finished := result.Exit.(Finished); finished && err != nil {
		result.Exit = Crashed{Detail: fmt.Sprintf("%v: %s", err, stderr)}
	}
	if crashed, isCrash := result.Exit.(Crashed); isCrash && stderr != "" {
		result.Exit = Crashed{Detail: crashed.Detail + ": " + stderr}
	}
	return result, nil
}

type tail struct {
	limit int
	data  []byte
}

func (t *tail) Write(chunk []byte) (int, error) {
	t.data = append(t.data, chunk...)
	if len(t.data) > t.limit {
		t.data = t.data[len(t.data)-t.limit:]
	}
	return len(chunk), nil
}

func (t *tail) String() string {
	return strings.TrimSpace(strings.ToValidUTF8(string(t.data), ""))
}
