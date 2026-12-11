package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/sync/errgroup"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/intake"
	"github.com/MobasirSarkar/beyondsleep/internal/pack"
	"github.com/MobasirSarkar/beyondsleep/internal/serve"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

func serveCommand(ctx context.Context, args []string) error {
	var configPath string
	if _, err := parseFlags(commandServe, args, func(flags *flag.FlagSet) {
		flags.StringVar(&configPath, "config", defaultConfig, "path to beyond.yaml")
	}); err != nil {
		return err
	}
	settings, err := loadConfig(configPath)
	if err != nil {
		return err
	}
	if err := sandbox.Check(ctx); err != nil {
		return err
	}
	folder, err := stateFolder()
	if err != nil {
		return err
	}
	store, err := sqlite.Open(ctx, filepath.Join(folder, databaseName))
	if err != nil {
		return err
	}
	env := proc.AllowedEnv(os.LookupEnv)
	worktrees, err := gitwork.NewWorkspace(gitBinary, ghBinary, folder, env)
	if err != nil {
		return errors.Join(err, store.Close())
	}
	base, err := os.Getwd()
	if err != nil {
		return errors.Join(err, store.Close())
	}
	packs := pack.Loader{Base: base, Dirs: settings.Packs, State: folder}
	if _, err := packs.Load(); err != nil {
		return errors.Join(err, store.Close())
	}
	server := serve.New(serve.Dependencies{
		Config:     settings,
		Store:      store,
		Players:    claude.NewRunner(claudeBinary, os.LookupEnv),
		CI:         github.NewClient(ghBinary, env),
		Worktrees:  worktrees,
		Missions:   intake.NewSource(gitBinary, base, env),
		SocketPath: filepath.Join(folder, socketName),
		Packs:      packs.Load,
		Logger:     slog.New(slog.NewTextHandler(os.Stderr, nil)),
	})
	return runServer(ctx, store, server)
}

func runServer(ctx context.Context, store *sqlite.Store, server *serve.Server) error {
	writerCtx, stopWriter := context.WithCancel(context.WithoutCancel(ctx))
	var writer sync.WaitGroup
	var writerErr error
	writer.Go(func() { writerErr = store.Writer.Run(writerCtx) })

	group, groupCtx := errgroup.WithContext(ctx)
	group.Go(func() error { return server.Run(groupCtx) })
	group.Go(func() error { return server.ServeSocket(groupCtx) })
	serveErr := group.Wait()

	stopWriter()
	writer.Wait()
	return errors.Join(serveErr, writerErr, store.Close())
}
