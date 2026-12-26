package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/MobasirSarkar/beyondsleep/internal/baserepo"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
)

// initCommand writes a base repo and stops short of committing, creating a
// GitHub repo or starting anything: those carry the user's name and money.
func initCommand(ctx context.Context, args []string, out io.Writer) error {
	repos := []repo.FullName{}
	flags, err := parseFlags(commandInit, args, func(flags *flag.FlagSet) {
		flags.Func("repo", "owner/name of a repo missions work on; repeat for more", func(raw string) error {
			fullName, err := repo.ParseFullName(raw)
			repos = append(repos, fullName)
			return err
		})
	})
	if err != nil {
		return err
	}
	if flags.NArg() != 1 || len(repos) == 0 {
		return &UsageError{Message: "init takes --repo <owner/name>, once or more, and then one folder"}
	}
	dir := flags.Arg(0)
	if err := baserepo.Create(baserepo.Request{Dir: dir, Repos: repos}); err != nil {
		return fmt.Errorf("init %s: %w", dir, err)
	}
	// In a fresh clone this changes nothing.
	if _, err := proc.Output(ctx, proc.Request{Binary: gitBinary, Args: []string{"init", "--quiet", "--initial-branch=main", "--", dir}, Env: proc.AllowedEnv(os.LookupEnv), Limit: maxConfigBytes}); err != nil {
		return fmt.Errorf("init %s: the files are written, but git init failed: %w", dir, err)
	}
	_, err = fmt.Fprintf(out, initNextSteps, dir)
	return err
}
