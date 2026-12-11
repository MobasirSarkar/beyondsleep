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

	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

func (e *RunError) Error() string {
	return fmt.Sprintf("claude: %s: %v", e.Stage, e.Err)
}

func (e *RunError) Unwrap() error {
	return e.Err
}

func NewRunner(binary string, lookup func(string) (string, bool)) *Runner {
	return &Runner{binary: binary, env: proc.AllowedEnv(lookup)}
}

func (r *Runner) Run(ctx context.Context, invocation Invocation, started func(sandbox.Namespace)) (Result, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cmd := r.command(ctx, invocation)
	stderr := &tail{ring: make([]byte, stderrTailBytes)}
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
	result, readErr := readResult(mirrored(stdout, invocation.Mirror))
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

func mirrored(stdout io.Reader, mirror Mirror) io.Reader {
	switch m := mirror.(type) {
	case MirrorTo:
		return io.TeeReader(stdout, &mirrorWriter{target: m.Writer})
	case NoMirror, nil:
	}
	return stdout
}

// Write never fails: a broken mirror must not end the player it watches.
func (w *mirrorWriter) Write(chunk []byte) (int, error) {
	if !w.broken {
		if _, err := w.target.Write(chunk); err != nil {
			w.broken = true
		}
	}
	return len(chunk), nil
}

func readResult(stdout io.Reader) (Result, error) {
	reader := bufio.NewReaderSize(stdout, readBufferBytes)
	found := Result{Exit: Crashed{Detail: "claude printed no result"}, Cost: UnknownCost{}, Output: NoOutput{}}
	line := make([]byte, 0, readBufferBytes)
	kind, overflow := "", false
	for {
		chunk, err := reader.ReadSlice('\n')
		if kind == "" && len(line) == 0 {
			kind = eventType(chunk)
		}
		if len(line)+len(chunk) <= maxLineBytes {
			line = append(line, chunk...)
		} else {
			overflow = true
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if kind == resultType {
			if overflow {
				return found, &RunError{Stage: "read result", Err: fmt.Errorf("result line is over %d bytes", maxLineBytes)}
			}
			parsed, parseErr := parseResultLine(line)
			if parseErr != nil {
				return found, &RunError{Stage: "parse result", Err: parseErr}
			}
			found = parsed
		}
		line, kind, overflow = line[:0], "", false
		if errors.Is(err, io.EOF) {
			return found, nil
		}
		if err != nil {
			_, _ = io.Copy(io.Discard, reader)
			return found, &RunError{Stage: "read output", Err: err}
		}
	}
}

func classify(ctx context.Context, result Result, err error, stderr string) (Result, error) {
	if ctx.Err() != nil {
		return Result{Exit: Stopped{}, Cost: result.Cost, Output: NoOutput{}}, nil
	}
	if _, finished := result.Exit.(Finished); finished && err != nil {
		result.Exit = Crashed{Detail: fmt.Sprintf("%v: %s", err, stderr)}
	}
	if crashed, isCrash := result.Exit.(Crashed); isCrash {
		detail := crashed.Detail
		if err != nil {
			detail += ": " + err.Error()
		}
		if stderr != "" {
			detail += ": " + stderr
		}
		result.Exit = Crashed{Detail: detail}
	}
	return result, nil
}

func (t *tail) Write(chunk []byte) (int, error) {
	if len(chunk) >= len(t.ring) {
		copy(t.ring, chunk[len(chunk)-len(t.ring):])
		t.next, t.full = 0, true
		return len(chunk), nil
	}
	written := copy(t.ring[t.next:], chunk)
	if written < len(chunk) {
		copy(t.ring, chunk[written:])
		t.full = true
	}
	t.next = (t.next + len(chunk)) % len(t.ring)
	if t.next == 0 {
		t.full = true
	}
	return len(chunk), nil
}

func (t *tail) String() string {
	text := t.ring[:t.next]
	if t.full {
		text = append(append([]byte(nil), t.ring[t.next:]...), t.ring[:t.next]...)
	}
	return strings.TrimSpace(strings.ToValidUTF8(string(text), ""))
}
