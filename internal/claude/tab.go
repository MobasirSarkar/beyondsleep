//go:build linux

package claude

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

// RunInTab runs Claude Code on beyond player's terminal until Claude quits or
// ctx ends, which means the tab is closing. Claude stays in beyond player's
// process group so the terminal reaches it.
func RunInTab(ctx context.Context, request TabRequest) (TabEnd, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cmd := exec.CommandContext(context.WithoutCancel(ctx), request.Binary, request.Args...)
	cmd.Dir = request.Dir
	cmd.Env = request.Env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = request.Stdin, request.Stdout, request.Stderr
	cmd.SysProcAttr = sandbox.PaneAttr()
	if err := cmd.Start(); err != nil {
		return nil, &RunError{Stage: "start", Err: err}
	}
	exited := make(chan struct{})
	var waiter sync.WaitGroup
	var waitErr error
	waiter.Go(func() {
		waitErr = cmd.Wait()
		close(exited)
	})
	defer waiter.Wait()
	if err := request.Started(cmd.Process.Pid); err != nil {
		stop(cmd, exited)
		return nil, &RunError{Stage: "report start", Err: err}
	}
	select {
	case <-exited:
		return QuitByItself{Detail: quitDetail(waitErr)}, nil
	case <-ctx.Done():
		stop(cmd, exited)
		return ClosedByOwner{}, nil
	}
}

func stop(cmd *exec.Cmd, exited <-chan struct{}) {
	_ = cmd.Process.Signal(syscall.SIGTERM)
	grace := time.NewTimer(tabStopGrace)
	defer grace.Stop()
	select {
	case <-exited:
	case <-grace.C:
		_ = cmd.Process.Kill()
		<-exited
	}
}

func quitDetail(err error) string {
	if exit, isExit := errors.AsType[*exec.ExitError](err); isExit {
		return fmt.Sprintf("claude quit with %s", exit.ProcessState)
	}
	if err != nil {
		return "claude quit: " + err.Error()
	}
	return "claude quit"
}
