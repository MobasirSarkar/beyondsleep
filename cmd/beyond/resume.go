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
	flags, err := parseFlags(commandResume, args, func(*flag.FlagSet) {})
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
	response, err := serve.Send(ctx, socket, serve.Request{Kind: serve.KindResume, Slug: flags.Arg(0), Note: note})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, response.Message)
	return err
}
