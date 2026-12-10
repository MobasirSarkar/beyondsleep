package status

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/clock"
	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/id"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

type Request struct {
	Missions    sqlite.MissionList
	Bugs        map[id.Request]mission.Text
	Events      sqlite.EventPage
	Facts       sqlite.StateFacts
	Runs        sqlite.RunSpans
	Repos       config.Repos
	NightStarts clock.TimeOfDay
	Zone        clock.Zone
	Now         time.Time
}

const (
	Nights    = 14
	Hours     = 48
	timestamp = time.RFC3339
)

func Window(nightStarts clock.TimeOfDay, zone clock.Zone, now time.Time) time.Time {
	return nightStarts.Latest(now, zone).AddDate(0, 0, -(Nights - 1))
}

func Build(req Request) (Snapshot, error) {
	snapshot := Snapshot{
		Version: Version, GeneratedAt: stamp(req.Now), Zone: req.Zone.Location().String(), NightStarts: req.NightStarts.String(),
		Missions: []Mission{}, Events: []Event{}, Corrupt: []CorruptRow{},
	}
	for _, current := range req.Missions.Missions {
		built, err := buildMission(current, req)
		if err != nil {
			return Snapshot{}, err
		}
		snapshot.Missions = append(snapshot.Missions, built)
	}
	repos := repoNames(req)
	for _, event := range req.Events.Events {
		built, err := buildEvent(event, repos[event.Mission])
		if err != nil {
			return Snapshot{}, err
		}
		snapshot.Events = append(snapshot.Events, built)
	}
	page, err := buildPage(req.Events)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.Page = page
	nights, err := nightSeries(req)
	if err != nil {
		return Snapshot{}, err
	}
	hours, err := hourSeries(req)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.Series = Series{Nights: nights, Hours: hours}
	for _, group := range [][]*sqlite.CorruptRowError{req.Missions.Corrupt, req.Events.Corrupt, req.Facts.Corrupt, req.Runs.Corrupt} {
		for _, corrupt := range group {
			snapshot.Corrupt = append(snapshot.Corrupt, CorruptRow{Table: corrupt.Table, Row: corrupt.Row, Error: corrupt.Err.Error()})
		}
	}
	return snapshot, nil
}

func Write(out io.Writer, snapshot Snapshot) error {
	return json.MarshalWrite(out, snapshot)
}

func buildMission(current sqlite.Mission, req Request) (Mission, error) {
	fullName := fullNameOf(req.Repos, current.File.Repo)
	state, err := buildState(current.State, fullName)
	if err != nil {
		return Mission{}, err
	}
	built := Mission{
		ID: current.ID.String(), Slug: current.File.Slug.String(), Title: current.File.Title.String(), Repo: current.File.Repo.String(),
		RepoName: fullName, State: state, LivesLeft: current.LivesLeft.Int64(), LivesStart: current.File.Lives.Int64(),
		Deadline: stamp(current.File.Deadline.Time()), DoneWhen: []string{}, Bosses: []string{},
	}
	for _, line := range current.File.DoneWhen {
		built.DoneWhen = append(built.DoneWhen, line.String())
	}
	for _, boss := range current.File.Bosses {
		built.Bosses = append(built.Bosses, boss.String())
	}
	run, err := buildRun(current.Run)
	if err != nil {
		return Mission{}, err
	}
	built.Run = run
	if stuck, isStuck := current.State.(engine.Stuck); isStuck {
		if reported, isBug := stuck.Reason.(engine.StuckBugReported); isBug {
			built.BugReport = req.Bugs[reported.Request].String()
		}
	}
	return built, nil
}

func buildRun(run sqlite.Run) (*Run, error) {
	switch r := run.(type) {
	case sqlite.NoOpenRun:
		return nil, nil
	case sqlite.OpenRun:
		kind, err := kindName(r.Kind)
		if err != nil {
			return nil, err
		}
		return &Run{ID: r.Run.String(), Session: r.Session.String(), Kind: kind, Slot: slotNumber(r.Slot), Started: stamp(r.Started)}, nil
	}
	return nil, fmt.Errorf("status: unknown run %T", run)
}

func buildEvent(event sqlite.Event, fullName string) (Event, error) {
	to, err := eventState(event.To, fullName)
	if err != nil {
		return Event{}, err
	}
	cause, err := buildCause(event.Cause)
	if err != nil {
		return Event{}, err
	}
	built := Event{ID: event.ID.String(), Mission: event.Mission.String(), At: stamp(event.At), From: event.From.String(), To: to, Cause: cause}
	if known, isKnown := event.Lives.(sqlite.KnownLives); isKnown {
		lives := known.Lives.Int64()
		built.LivesLeft = &lives
	}
	return built, nil
}

func eventState(state sqlite.EventState, fullName string) (State, error) {
	switch s := state.(type) {
	case sqlite.StateWithData:
		return buildState(s.State, fullName)
	case sqlite.StateTagOnly:
		return State{Name: s.Tag.String()}, nil
	}
	return State{}, fmt.Errorf("status: unknown event state %T", state)
}

func buildState(state engine.State, fullName string) (State, error) {
	switch s := state.(type) {
	case engine.Queued:
		return State{Name: "queued", Since: stamp(s.Since)}, nil
	case engine.Playing:
		return State{Name: "playing", Session: s.Session.String(), Since: stamp(s.Since)}, nil
	case engine.WaitingCI:
		return withPR(State{Name: "waiting_ci", Session: s.Session.String(), Head: s.Head.String()}, s.PR, fullName), nil
	case engine.Checkpoint:
		return withPR(State{Name: "checkpoint", Session: s.Session.String(), Head: s.Head.String()}, s.PR, fullName), nil
	case engine.Won:
		return withPR(State{Name: "won", Head: s.Head.String()}, s.PR, fullName), nil
	case engine.Failed:
		failed := withPR(State{Name: "failed", Unmet: []string{}}, s.PR, fullName)
		for _, line := range s.Unmet {
			failed.Unmet = append(failed.Unmet, line.String())
		}
		return failed, nil
	case engine.Stuck:
		return stuckState(s.Reason)
	}
	return State{}, fmt.Errorf("status: unknown state %T", state)
}

func stuckState(reason engine.StuckReason) (State, error) {
	switch r := reason.(type) {
	case engine.StuckNoPullRequest:
		return State{Name: "stuck", Reason: "no_pull_request"}, nil
	case engine.StuckCrashed:
		return State{Name: "stuck", Reason: "crashed"}, nil
	case engine.StuckBudgetSpent:
		return State{Name: "stuck", Reason: "budget_spent"}, nil
	case engine.StuckBugReported:
		return State{Name: "stuck", Reason: "bug_reported", Request: r.Request.String()}, nil
	case engine.StuckDeadline:
		return State{Name: "stuck", Reason: "deadline", At: stamp(r.At)}, nil
	}
	return State{}, fmt.Errorf("status: unknown stuck reason %T", reason)
}

func withPR(state State, pr repo.PRNumber, fullName string) State {
	state.PR = pr.Int64()
	if fullName != "" {
		state.PRURL = "https://github.com/" + fullName + "/pull/" + pr.String()
	}
	return state
}

func buildPage(page sqlite.EventPage) (Page, error) {
	built := Page{}
	switch c := page.Next.(type) {
	case sqlite.FromStart:
	case sqlite.AfterEvent:
		built.Next = c.Event.String()
	default:
		return Page{}, fmt.Errorf("status: unknown cursor %T", page.Next)
	}
	switch page.State.(type) {
	case sqlite.PageComplete:
		built.State = "complete"
	case sqlite.PagePartial:
		built.State = "partial"
	default:
		return Page{}, fmt.Errorf("status: unknown page state %T", page.State)
	}
	return built, nil
}

func repoNames(req Request) map[id.Mission]string {
	names := map[id.Mission]string{}
	for _, current := range req.Missions.Missions {
		names[current.ID] = fullNameOf(req.Repos, current.File.Repo)
	}
	return names
}

func fullNameOf(repos config.Repos, name repo.Name) string {
	found, err := repos.Lookup(name)
	if err != nil {
		return ""
	}
	return found.FullName.String()
}

func kindName(kind sqlite.RunKind) (string, error) {
	switch kind.(type) {
	case sqlite.PlayRun:
		return "play", nil
	case sqlite.CheckpointRun:
		return "checkpoint", nil
	}
	return "", fmt.Errorf("status: unknown run kind %T", kind)
}

func slotNumber(slot sqlite.Slot) int64 {
	if player, isPlayer := slot.(sqlite.PlayerSlot); isPlayer {
		return player.Int64()
	}
	return 0
}

func stamp(at time.Time) string {
	return at.UTC().Format(timestamp)
}
