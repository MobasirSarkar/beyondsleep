package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/serve"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
	"github.com/MobasirSarkar/beyondsleep/pkg/safetext"
)

// playerCommand is what an Orca player tab runs. It starts Claude Code on the
// tab's terminal in its own namespace and tells serve when Claude quits or
// the tab closes. Closing a tab sends SIGTERM to its group and SIGHUP to the
// terminal's session; both end the tab's run.
func playerCommand(ctx context.Context, args []string) error {
	var socket string
	flags, err := parseFlags(commandPlayer, args, func(flags *flag.FlagSet) {
		flags.StringVar(&socket, "socket", "", "beyond serve's socket")
	})
	if err != nil {
		return err
	}
	if flags.NArg() != 1 || socket == "" {
		return &UsageError{Message: "player takes --socket and one run token"}
	}
	token := flags.Arg(0)
	closing, stop := signal.NotifyContext(ctx, syscall.SIGHUP)
	defer stop()
	report := context.WithoutCancel(ctx)
	start, err := serve.Send(report, socket, serve.Request{Kind: serve.KindPlayerStart, Token: token})
	if err != nil {
		return err
	}
	end, err := claude.RunInTab(closing, claude.TabRequest{
		Binary: claudeBinary,
		Dir:    start.Dir,
		Args:   start.Args,
		Env:    append(proc.TabEnv(os.LookupEnv), start.Env...),
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Started: func(pid int) error {
			_, err := serve.Send(report, socket, serve.Request{Kind: serve.KindPlayerRunning, Token: token, PID: int64(pid)})
			return err
		},
	})
	if err != nil {
		return errors.Join(err, quit(report, socket, token, err.Error()))
	}
	switch e := end.(type) {
	case claude.ClosedByOwner:
		_, err := serve.Send(report, socket, serve.Request{Kind: serve.KindTabClosed, Token: token})
		return err
	case claude.QuitByItself:
		return quit(report, socket, token, e.Detail)
	}
	return nil
}

func quit(ctx context.Context, socket, token, detail string) error {
	_, err := serve.Send(ctx, socket, serve.Request{Kind: serve.KindPlayerQuit, Token: token, Note: safetext.Clip(safetext.Printable(detail), quitDetailBytes)})
	return err
}

// turnEndedCommand is the player's Claude Code Stop hook.
func turnEndedCommand(ctx context.Context, args []string) error {
	if _, err := parseFlags(commandTurnEnded, args, func(*flag.FlagSet) {}); err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, hookInputBytes))
	if err != nil {
		return err
	}
	socket, token, err := playerSocket()
	if err != nil {
		return err
	}
	work, unreadable := claude.LeftRunning(raw)
	names := make([]string, 0, len(work))
	for _, kind := range work {
		names = append(names, kind.String())
	}
	_, err = serve.Send(ctx, socket, serve.Request{Kind: serve.KindTurnEnded, Token: token, Work: names})
	return errors.Join(err, unreadable)
}

// turnStartedCommand is the player's Claude Code UserPromptSubmit hook. It
// prints nothing, because Claude reads what such a hook prints.
func turnStartedCommand(ctx context.Context, args []string) error {
	if _, err := parseFlags(commandTurnStarted, args, func(*flag.FlagSet) {}); err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(os.Stdin, hookInputBytes))
	socket, token, err := playerSocket()
	if err != nil {
		return err
	}
	_, err = serve.Send(ctx, socket, serve.Request{Kind: serve.KindTurnStarted, Token: token})
	return err
}

// statusLineCommand is the player's Claude Code status line. It reports the
// session's cost to serve, which stops the player at its budget.
func statusLineCommand(ctx context.Context, args []string, out io.Writer) error {
	if _, err := parseFlags(commandStatusLine, args, func(*flag.FlagSet) {}); err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, hookInputBytes))
	if err != nil {
		return err
	}
	cost, err := claude.StatusCost(raw)
	if err != nil {
		_, writeErr := fmt.Fprintln(out, "Beyond Sleep · cost unknown")
		return writeErr
	}
	line := "Beyond Sleep · $" + cost.String() + " spent"
	socket, token, err := playerSocket()
	if err == nil {
		_, err = serve.Send(ctx, socket, serve.Request{Kind: serve.KindCost, Token: token, Cost: cost.String()})
	}
	if err != nil {
		line += " · beyond serve did not hear it"
	}
	_, err = fmt.Fprintln(out, line)
	return err
}

func playerSocket() (string, string, error) {
	socket, token := os.Getenv(socketEnv), os.Getenv(runTokenEnv)
	if socket == "" || token == "" {
		return "", "", errors.New("this command only works inside a running player")
	}
	return socket, token, nil
}
