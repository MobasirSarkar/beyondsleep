package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/MobasirSarkar/beyondsleep/internal/serve"
	"github.com/MobasirSarkar/beyondsleep/internal/stream"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func eventsCommand(ctx context.Context, args []string, out io.Writer) error {
	var after string
	flags, err := parseFlags(commandEvents, args, func(set *flag.FlagSet) {
		set.StringVar(&after, "after", "", "start after this event id; leave out to start now")
	})
	if err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return &UsageError{Message: "events takes only --after"}
	}
	if after != "" {
		if _, err := id.Parse[id.Event](after); err != nil {
			return &UsageError{Message: "events: --after: " + err.Error()}
		}
	}
	socket, err := socketPath()
	if err != nil {
		return err
	}
	err = serve.Subscribe(ctx, serve.SubscribeOptions{SocketPath: socket, After: after}, func(event stream.Event) error {
		return stream.Write(out, event)
	})
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

// pushedCommand is for a git hook on the arena, for a repo GitHub does not have.
func pushedCommand(ctx context.Context, args []string, out io.Writer) error {
	flags, err := parseFlags(commandPushed, args, func(*flag.FlagSet) {})
	if err != nil {
		return err
	}
	if flags.NArg() != 3 {
		return &UsageError{Message: "pushed takes a repo name, a branch and the commit it points to now"}
	}
	socket, err := socketPath()
	if err != nil {
		return err
	}
	response, err := serve.Send(ctx, socket, serve.Request{Kind: serve.KindPushed, Repo: flags.Arg(0), Branch: flags.Arg(1), Commit: flags.Arg(2)})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, response.Message)
	return err
}
