package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/recap"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/safetext"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

const (
	recapWindow  = 24 * time.Hour
	statusRecent = 50
)

type snapshot struct {
	settings config.Config
	missions []sqlite.Mission
	corrupt  []*sqlite.CorruptRowError
	bugs     map[id.Request]mission.Text
}

func statusCommand(ctx context.Context, args []string, out io.Writer) error {
	var options statusOptions
	return withSnapshot(ctx, commandStatus, args, options.define, func(reader *sqlite.Reader, view snapshot) error {
		if options.json {
			return writeStatusJSON(ctx, reader, view, options, out)
		}
		return writeStatusText(view, out)
	})
}

func writeStatusText(view snapshot, out io.Writer) error {
	zone := view.settings.Zone.Location()
	for _, current := range view.missions {
		line := fmt.Sprintf("%-28s %-11s lives %s  by %s  %s\n",
			current.File.Slug, stateName(current.State), current.LivesLeft, current.File.Deadline.Time().In(zone).Format("Mon 15:04"), current.File.Title)
		if _, err := io.WriteString(out, safetext.Printable(line)); err != nil {
			return err
		}
	}
	for _, corrupt := range view.corrupt {
		if _, err := io.WriteString(out, safetext.Printable(fmt.Sprintf("%-28s corrupt     %v\n", corrupt.Row, corrupt.Err))); err != nil {
			return err
		}
	}
	return nil
}

func recapCommand(ctx context.Context, args []string, out io.Writer) error {
	return withSnapshot(ctx, commandRecap, args, func(*flag.FlagSet) {}, func(_ *sqlite.Reader, view snapshot) error {
		return writeRecap(view, out)
	})
}

func writeRecap(view snapshot, out io.Writer) error {
	now := time.Now()
	var recent []sqlite.Mission
	for _, current := range view.missions {
		if current.File.Deadline.Time().After(now.Add(-recapWindow)) {
			recent = append(recent, current)
		}
	}
	return recap.Write(out, recap.Request{
		Missions: recent, Repos: fullNames(view.settings), Bugs: view.bugs, Theme: view.settings.Theme, Zone: view.settings.Zone, Now: now,
	})
}

func withSnapshot(ctx context.Context, name string, args []string, extra func(*flag.FlagSet), use func(*sqlite.Reader, snapshot) error) error {
	var configPath string
	if _, err := parseFlags(name, args, func(flags *flag.FlagSet) {
		flags.StringVar(&configPath, "config", defaultConfig, "path to beyond.yaml")
		extra(flags)
	}); err != nil {
		return err
	}
	settings, err := loadConfig(configPath)
	if err != nil {
		return err
	}
	folder, err := stateFolder()
	if err != nil {
		return err
	}
	reader, closeReader, err := sqlite.OpenReader(ctx, filepath.Join(folder, databaseName))
	if err != nil {
		return err
	}
	view, err := readFrom(ctx, reader)
	if err == nil {
		view.settings = settings
		err = use(reader, view)
	}
	return errors.Join(err, closeReader())
}

func readFrom(ctx context.Context, reader *sqlite.Reader) (snapshot, error) {
	limit, err := sqlite.ParseRecentLimit(statusRecent)
	if err != nil {
		return snapshot{}, err
	}
	list, err := reader.RecentMissions(ctx, limit)
	if err != nil {
		return snapshot{}, err
	}
	bugs := map[id.Request]mission.Text{}
	for _, current := range list.Missions {
		stuck, isStuck := current.State.(engine.Stuck)
		if !isStuck {
			continue
		}
		reported, isBug := stuck.Reason.(engine.StuckBugReported)
		if !isBug {
			continue
		}
		body, err := reader.BugReportBody(ctx, reported.Request)
		if err != nil {
			return snapshot{}, err
		}
		bugs[reported.Request] = body
	}
	return snapshot{missions: list.Missions, corrupt: list.Corrupt, bugs: bugs}, nil
}

func fullNames(settings config.Config) map[repo.Name]repo.FullName {
	names := map[repo.Name]repo.FullName{}
	for _, entry := range settings.Repos.Sorted() {
		names[entry.Name] = entry.FullName
	}
	return names
}

func stateName(state engine.State) string {
	switch state.(type) {
	case engine.Queued:
		return "queued"
	case engine.Playing:
		return "playing"
	case engine.WaitingCI:
		return "waiting-ci"
	case engine.Checkpoint:
		return "checkpoint"
	case engine.Won:
		return "won"
	case engine.Failed:
		return "failed"
	case engine.Stuck:
		return "stuck"
	}
	return "unknown"
}
