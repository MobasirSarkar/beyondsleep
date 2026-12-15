//go:build unix

package proc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"syscall"
)

// CLAUDE_CONFIG_DIR lets the arena pick which Claude Code login and settings players use.
var allowedEnv = []string{
	"HOME", "PATH", "USER", "LOGNAME", "LANG", "LC_ALL", "TMPDIR",
	"XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "SSH_AUTH_SOCK",
	"CLAUDE_CONFIG_DIR",
}

// Orca's Claude Code hooks report to the tab through these, so its agent status works.
var orcaTabEnv = []string{
	"ORCA_AGENT_HOOK_PORT", "ORCA_AGENT_HOOK_TOKEN", "ORCA_AGENT_HOOK_ENDPOINT", "ORCA_AGENT_HOOK_ENV", "ORCA_AGENT_HOOK_VERSION",
	"ORCA_PANE_KEY", "ORCA_TAB_ID", "ORCA_WORKTREE_ID",
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("%s %s: %v: %s", e.Binary, strings.Join(e.Args, " "), e.Err, e.Stderr)
}

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("%s: output larger than %d bytes", e.Binary, e.Limit)
}

func (e *ExitError) Unwrap() error {
	return e.Err
}

func AllowedEnv(lookup func(string) (string, bool)) []string {
	env := make([]string, 0, len(allowedEnv))
	for _, key := range allowedEnv {
		if value, present := lookup(key); present {
			env = append(env, key+"="+value)
		}
	}
	return env
}

// TabEnv is the allow-list for a player that runs in an Orca tab: the usual
// list plus the variables Orca set in that tab.
func TabEnv(lookup func(string) (string, bool)) []string {
	env := AllowedEnv(lookup)
	for _, key := range orcaTabEnv {
		if value, present := lookup(key); present {
			env = append(env, key+"="+value)
		}
	}
	return env
}

func Output(ctx context.Context, request Request) ([]byte, error) {
	cmd := exec.CommandContext(ctx, request.Binary, request.Args...)
	cmd.Dir = request.Dir
	cmd.Env = request.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = stopGrace
	var stderr bytes.Buffer
	cmd.Stderr = &limitedWriter{buffer: &stderr, limit: maxStderrBytes}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, &ExitError{Binary: request.Binary, Args: request.Args, Err: err}
	}
	if err := cmd.Start(); err != nil {
		return nil, &ExitError{Binary: request.Binary, Args: request.Args, Err: err}
	}
	limit := request.Limit
	if limit <= 0 {
		limit = maxOutputBytes
	}
	output, readErr := io.ReadAll(io.LimitReader(stdout, int64(limit)+1))
	_, _ = io.Copy(io.Discard, stdout)
	waitErr := cmd.Wait()
	if err := errors.Join(readErr, waitErr); err != nil {
		return nil, &ExitError{Binary: request.Binary, Args: request.Args, Stderr: strings.TrimSpace(stderr.String()), Stdout: output[:min(len(output), limit)], Err: err}
	}
	if len(output) > limit {
		return nil, &TooLargeError{Binary: request.Binary, Limit: limit}
	}
	return output, nil
}

func (w *limitedWriter) Write(chunk []byte) (int, error) {
	room := w.limit - w.buffer.Len()
	if room > 0 {
		w.buffer.Write(chunk[:min(room, len(chunk))])
	}
	return len(chunk), nil
}
