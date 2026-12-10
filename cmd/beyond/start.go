package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/serve"
)

func startCommand(ctx context.Context, args []string, out io.Writer) error {
	flags, err := parseFlags(commandStart, args, func(*flag.FlagSet) {})
	if err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return &UsageError{Message: "start takes one mission file"}
	}
	path := flags.Arg(0)
	raw, err := readLimited(path, mission.MaxFileSize)
	if err != nil {
		return err
	}
	socket, err := socketPath()
	if err != nil {
		return err
	}
	response, err := serve.Send(ctx, socket, serve.Request{Kind: serve.KindStart, Slug: filepath.Base(path), File: string(raw)})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, response.Message)
	return err
}
