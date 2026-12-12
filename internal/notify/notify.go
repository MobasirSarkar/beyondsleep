// Package notify runs the owner's command on each mission state change, so a
// watcher hears of it without polling beyond status.
package notify

import (
	"context"
	"slices"

	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
	"github.com/MobasirSarkar/beyondsleep/pkg/safetext"
)

func New(command config.Command, env []string) Command {
	return Command{program: command.Program(), args: command.Args(), env: env}
}

func (c Command) Send(ctx context.Context, notice Notice) error {
	runCtx, cancel := context.WithTimeout(ctx, runWait)
	defer cancel()
	args := slices.Concat(c.args, []string{notice.Mission, notice.State, safetext.Printable(notice.Note)})
	_, err := proc.Output(runCtx, proc.Request{Binary: c.program, Args: args, Env: c.env, Limit: outputLimit})
	return err
}
