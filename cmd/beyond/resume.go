package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/serve"
)

func resumeCommand(ctx context.Context, args []string, out io.Writer) error {
	var budget, lives, by string
	flags, err := parseFlags(commandResume, args, func(set *flag.FlagSet) {
		set.StringVar(&budget, "budget", "", "new total budget in USD")
		set.StringVar(&lives, "lives", "", "more checkpoint retries for the mission")
		set.StringVar(&by, "by", "", "new deadline: HH:MM or an RFC 3339 time; needed when the old one has passed")
	})
	if err != nil {
		return err
	}
	if flags.NArg() < 2 {
		return &UsageError{Message: "resume takes a mission name and what was fixed"}
	}
	socket, err := socketPath()
	if err != nil {
		return err
	}
	note := strings.Join(flags.Args()[1:], " ")
	response, err := serve.Send(ctx, socket, serve.Request{Kind: serve.KindResume, Slug: flags.Arg(0), Note: note, Budget: budget, Lives: lives, By: by})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, response.Message)
	return err
}
