package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/serve"
)

func bugCommand(ctx context.Context, args []string, out io.Writer) error {
	flags, err := parseFlags(commandBug, args, func(*flag.FlagSet) {})
	if err != nil {
		return err
	}
	problem := strings.Join(flags.Args(), " ")
	if problem == "" {
		return &UsageError{Message: "describe the problem"}
	}
	socket, token := os.Getenv(socketEnv), os.Getenv(runTokenEnv)
	if socket == "" || token == "" {
		return errors.New("bug only works inside a running player")
	}
	response, err := serve.Send(ctx, socket, serve.Request{Kind: serve.KindBug, Token: token, Problem: problem})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, response.Message)
	return err
}
