package main

import (
	"context"
	"flag"
	"io"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/clock"
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

type statusOptions struct {
	json        bool
	since       string
	nightStarts string
	limit       int
}

const (
	defaultNightStarts = "22:00"
	defaultEventPage   = 500
)

func (o *statusOptions) define(flags *flag.FlagSet) {
	flags.BoolVar(&o.json, "json", false, "print a versioned JSON snapshot")
	flags.StringVar(&o.since, "since", "", "only events after this event id")
	flags.StringVar(&o.nightStarts, "night-starts", defaultNightStarts, "local HH:MM when a night begins")
	flags.IntVar(&o.limit, "limit", defaultEventPage, "most events in one snapshot")
}

func writeStatusJSON(ctx context.Context, reader *sqlite.Reader, view snapshot, options statusOptions, out io.Writer) error {
	cursor, err := parseCursor(options.since)
	if err != nil {
		return err
	}
	nightStarts, err := clock.ParseTimeOfDay(options.nightStarts)
	if err != nil {
		return &UsageError{Message: "status: --night-starts: " + err.Error()}
	}
	size, err := sqlite.ParsePageSize(options.limit)
	if err != nil {
		return &UsageError{Message: "status: --limit: " + err.Error()}
	}
	now := time.Now()
	window := status.Window(nightStarts, view.settings.Zone, now)
	events, err := reader.EventsAfter(ctx, cursor, size)
	if err != nil {
		return err
	}
	facts, err := reader.StateFactsSince(ctx, window)
	if err != nil {
		return err
	}
	runs, err := reader.RunsSince(ctx, window)
	if err != nil {
		return err
	}
	built, err := status.Build(status.Request{
		Missions: sqlite.MissionList{Missions: view.missions, Corrupt: view.corrupt}, Bugs: view.bugs, Events: events, Facts: facts, Runs: runs,
		Repos: view.settings.Repos, NightStarts: nightStarts, Zone: view.settings.Zone, Now: now,
	})
	if err != nil {
		return err
	}
	return status.Write(out, built)
}

func parseCursor(raw string) (sqlite.EventCursor, error) {
	if raw == "" {
		return sqlite.FromStart{}, nil
	}
	event, err := id.Parse[id.Event](raw)
	if err != nil {
		return nil, &UsageError{Message: "status: --since: " + err.Error()}
	}
	return sqlite.AfterEvent{Event: event}, nil
}
