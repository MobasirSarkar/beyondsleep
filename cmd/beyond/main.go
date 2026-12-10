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
)

const (
	commandServe  = "serve"
	commandStart  = "start"
	commandStatus = "status"
	commandRecap  = "recap"
	commandBug    = "bug"
)

type UsageError struct{ Message string }

func (e *UsageError) Error() string {
	return e.Message
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop)
	err := run(ctx, os.Args[1:], os.Stdout)
	stop()
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, "beyond:", err)
	if _, usage := errors.AsType[*UsageError](err); usage {
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	os.Exit(1)
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return &UsageError{Message: "name a command"}
	}
	command, rest := args[0], args[1:]
	switch command {
	case commandServe:
		return serveCommand(ctx, rest)
	case commandStart:
		return startCommand(ctx, rest, out)
	case commandStatus:
		return statusCommand(ctx, rest, out)
	case commandRecap:
		return recapCommand(ctx, rest, out)
	case commandBug:
		return bugCommand(ctx, rest, out)
	case commandBoard:
		return boardCommand(ctx, rest, out)
	}
	return &UsageError{Message: fmt.Sprintf("unknown command %q", command)}
}

func parseFlags(name string, args []string, define func(*flag.FlagSet)) (*flag.FlagSet, error) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	define(flags)
	if err := flags.Parse(args); err != nil {
		return nil, &UsageError{Message: name + ": " + err.Error()}
	}
	return flags, nil
}

const usageText = `
usage:
  beyond serve [--config beyond.yaml]     run the engine (arena)
  beyond start <mission.md>               queue a mission (paths stay inside the current folder)
  beyond status [--config beyond.yaml]    list recent missions
         [--json] [--since <event id>] [--limit 500]
  beyond recap [--config beyond.yaml]     print the recap
  beyond bug <problem>                    report a broken setup (players only)
  beyond board [--config board.yaml]      open the Mission Board (laptop)
         [--listen 127.0.0.1:7777]
`
