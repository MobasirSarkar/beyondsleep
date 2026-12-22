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
	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/intake"
	"github.com/MobasirSarkar/beyondsleep/internal/notify"
	"github.com/MobasirSarkar/beyondsleep/internal/orca"
	"github.com/MobasirSarkar/beyondsleep/internal/pack"
	"github.com/MobasirSarkar/beyondsleep/internal/serve"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/dirusers"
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
	watching, runs, err := watchingFor(settings.Watch, folder, env)
	if err != nil {
		return errors.Join(err, store.Close())
	}
	claudeHome, err := claudeHome()
	if err != nil {
		return errors.Join(err, store.Close())
	}
	defer func() { _ = runs.Close() }()
	gh := github.NewClient(ghBinary, env)
	server := serve.New(serve.Dependencies{
		Config:     settings,
		Store:      store,
		Players:    claude.NewRunner(claudeBinary, os.LookupEnv),
		CI:         gh,
		Branches:   gh,
		Worktrees:  worktrees,
		Missions:   intake.NewSource(gitBinary, base, env),
		Folders:    dirusers.Proc{},
		SocketPath: filepath.Join(folder, socketName),
		Packs:      packs.Load,
		Watching:   watching,
		Notifying:  notifyingFor(settings.Notify, env),
		Logger:     slog.New(slog.NewTextHandler(os.Stderr, nil)),
		ClaudeHome: claudeHome,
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
	group.Go(func() error { return server.FollowBranches(groupCtx) })
	serveErr := group.Wait()

	stopWriter()
	writer.Wait()
	return errors.Join(serveErr, writerErr, store.Close())
}

// Run logs exist only while a player runs, so any left over are from a serve that died.
func watchingFor(choice config.Watch, folder string, env []string) (serve.Watching, *os.Root, error) {
	state, err := os.OpenRoot(folder)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = state.Close() }()
	if err := state.RemoveAll(runsFolder); err != nil {
		return nil, nil, err
	}
	if err := state.Mkdir(runsFolder, stateFolderMode); err != nil {
		return nil, nil, err
	}
	runs, err := state.OpenRoot(runsFolder)
	if err != nil {
		return nil, nil, err
	}
	switch c := choice.(type) {
	case config.WatchInOrca:
		beyond, err := os.Executable()
		if err != nil {
			return nil, nil, errors.Join(err, runs.Close())
		}
		return serve.WatchingIn{Viewer: orca.NewViewer(c.CLI.String(), beyond, env), Runs: runs, Players: playerView(c.Players, beyond)}, runs, nil
	case config.NoWatch:
	}
	return serve.NotWatching{}, runs, nil
}

func playerView(choice config.PlayerView, beyond string) serve.PlayerView {
	switch choice.(type) {
	case config.PlayersInTab:
		return serve.PlayersInTab{Beyond: beyond}
	case config.PlayersInLog:
	}
	return serve.PlayersInLog{}
}

func notifyingFor(setting config.Notify, env []string) serve.Notifying {
	switch n := setting.(type) {
	case config.NoNotify:
		return serve.NotNotifying{}
	case config.NotifyWith:
		return serve.NotifyingWith{Notifier: notify.New(n.Command, env)}
	}
	return serve.NotNotifying{}
}

// claudeHome is where Claude keeps its login and transcripts when Orca
// chooses no account: CLAUDE_CONFIG_DIR, else ~/.claude.
func claudeHome() (string, error) {
	if home := os.Getenv("CLAUDE_CONFIG_DIR"); home != "" {
		return home, nil
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(user, ".claude"), nil
}
