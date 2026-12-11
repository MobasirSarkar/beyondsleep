package main

import (
	"context"
	"flag"
	"io"

	"github.com/MobasirSarkar/beyondsleep/internal/watch"
)

func watchCommand(ctx context.Context, args []string, out io.Writer) error {
	flags, err := parseFlags(commandWatch, args, func(*flag.FlagSet) {})
	if err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return &UsageError{Message: "watch takes one run log"}
	}
	return watch.Follow(ctx, watch.FollowRequest{Path: flags.Arg(0), Out: out})
}
