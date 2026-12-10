//go:build unix

package claude

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"syscall"
	"time"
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

var allowedEnv = []string{
	"HOME", "PATH", "USER", "LOGNAME", "LANG", "LC_ALL", "TMPDIR",
	"XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "SSH_AUTH_SOCK",
}

func NewRunner(binary string, lookup func(string) (string, bool)) *Runner {
	env := make([]string, 0, len(allowedEnv))
	for _, key := range allowedEnv {
		if value, present := lookup(key); present {
			env = append(env, key+"="+value)
		}
	}
	return &Runner{binary: binary, env: env}
}

func (r *Runner) Run(ctx context.Context, invocation Invocation) (Result, error) {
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
	result, readErr := readResult(stdout)
	waitErr := cmd.Wait()
	killGroup(cmd)
	return classify(ctx, result, errors.Join(readErr, waitErr), stderr.String())
}

func (r *Runner) command(ctx context.Context, invocation Invocation) *exec.Cmd {
	cmd := exec.CommandContext(ctx, r.binary, invocation.Args...)
	cmd.Dir = invocation.Dir
	cmd.Env = append(append([]string(nil), r.env...), invocation.Env...)
	cmd.Stdin = strings.NewReader(invocation.Prompt)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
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

func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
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
