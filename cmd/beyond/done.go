package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/serve"
)

// done without --pr closes the mission: it ends with no pull request needed.
func doneCommand(ctx context.Context, args []string, out io.Writer) error {
	var pr int64
	flags, err := parseFlags(commandDone, args, func(set *flag.FlagSet) {
		set.Int64Var(&pr, "pr", 0, "the merged pull request from the mission's branch; leave out to close the mission without one")
	})
	if err != nil {
		return err
	}
	if pr < 0 || flags.NArg() < 2 {
		return &UsageError{Message: "done takes a mission name and why it is done, and --pr <number> when a merged pull request finished it"}
	}
	socket, err := socketPath()
	if err != nil {
		return err
	}
	note := strings.Join(flags.Args()[1:], " ")
	response, err := serve.Send(ctx, socket, serve.Request{Kind: serve.KindDone, Slug: flags.Arg(0), PR: pr, Note: note})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, response.Message)
	return err
}
