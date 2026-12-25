package serve

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func (s *Server) tick(ctx context.Context) {
	s.takeIn(ctx)
	s.refreshAccounts(ctx, time.Now())
	completed := s.collectFinished()
	s.restAccounts(ctx, completed)
	list, err := s.deps.Store.ActiveMissions(ctx)
	if err != nil {
		s.deps.Logger.Error("read missions", "err", err)
		return
	}
	for _, corrupt := range list.Corrupt {
		s.deps.Logger.Error("skipping a corrupt mission", "err", corrupt)
	}
	missions := list.Missions
	ended := maps.Clone(completed)
	free := s.deps.Config.Players.Count() - len(s.running)
	keep := map[id.Mission]struct{}{}
	for _, current := range missions {
		delete(ended, current.ID)
		if keepsPane(current.State) {
			keep[current.ID] = struct{}{}
		}
		next, err := s.plan(ctx, current, completed, &free)
		if err != nil {
			s.deps.Logger.Error("plan mission", "mission", current.File.Slug.String(), "err", err)
			continue
		}
		s.apply(ctx, next)
	}
	s.endStoppedRuns(ctx, ended)
	s.sweepPanes(ctx, keep)
	s.cleanUp(ctx, time.Now())
}

// A player stopped because its mission ended (a deadline, or done by hand)
// finishes after the state change. Its mission is no longer active, so no plan
// records the run's end and cost; this does.
func (s *Server) endStoppedRuns(ctx context.Context, ended map[id.Mission]finishedRun) {
	now := time.Now()
	for missionID, done := range ended {
		if err := s.deps.Store.Commit(ctx, sqlite.Batch{RunEnds: []sqlite.RunEnd{runEnd(missionID, done, now)}}); err != nil {
			s.deps.Logger.Error("record a stopped run", "mission", missionID.String(), "err", err)
		}
	}
}

func (s *Server) collectFinished() map[id.Mission]finishedRun {
	completed := map[id.Mission]finishedRun{}
	for {
		select {
		case done := <-s.finished:
			completed[done.mission] = done
			if active, present := s.running[done.mission]; present && active.run == done.run {
				s.tokens.remove(active.token)
				delete(s.running, done.mission)
			}
		default:
			return completed
		}
	}
}

func (s *Server) plan(ctx context.Context, current sqlite.Mission, completed map[id.Mission]finishedRun, free *int) (step, error) {
	now := time.Now()
	if waits, err := s.waitsForOthers(ctx, current); waits || err != nil {
		return step{mission: current}, err
	}
	observed, err := s.observe(ctx, current, completed, free)
	if err != nil {
		return step{}, err
	}
	spent, err := s.deps.Store.MissionSpend(ctx, current.ID)
	if err != nil {
		return step{}, err
	}
	lastRed, err := s.deps.Store.LastRed(ctx, current.ID)
	if err != nil {
		return step{}, err
	}
	starts, err := s.deps.Store.RunStarts(ctx, current.ID)
	if err != nil {
		return step{}, err
	}
	left := current.File.Budget.Minus(spent)
	decision, err := engine.Decide(engine.Input{
		State:       current.State,
		Deadline:    current.File.Deadline,
		Left:        left,
		LastRed:     lastRed,
		Starts:      starts,
		Observation: observed,
		Now:         now,
	})
	if err != nil {
		return step{}, err
	}
	next := step{mission: current, left: left, decision: decision}
	next.batch.RunEnds = append(next.batch.RunEnds, s.endedRuns(current, completed, now)...)
	if changed(current, decision) {
		next.batch.Changes = append(next.batch.Changes, sqlite.Change{
			Mission: current.ID, Expected: current.Version, State: decision.State, Cause: observed, At: now,
		})
	}
	return s.prepareActions(next, now)
}

func (s *Server) apply(ctx context.Context, next step) {
	err := s.commit(ctx, next)
	if conflict, isConflict := errors.AsType[*sqlite.VersionConflictError](err); isConflict {
		s.deps.Logger.Warn("mission changed during the tick; it will be read again", "mission", conflict.Mission.String())
		return
	}
	if err != nil {
		s.deps.Logger.Error("commit", "mission", next.mission.File.Slug.String(), "err", err)
	}
}

func (s *Server) commit(ctx context.Context, next step) error {
	if len(next.batch.Changes) == 0 && len(next.batch.RunEnds) == 0 && len(next.batch.RunStarts) == 0 {
		s.stopRuns(next)
		return nil
	}
	if err := s.deps.Store.Commit(ctx, next.batch); err != nil {
		return err
	}
	s.stopRuns(next)
	for _, start := range next.starts {
		s.launch(ctx, start)
	}
	if len(next.batch.Changes) > 0 {
		source := rowSource{mission: next.mission, state: next.decision.State}
		s.showRow(ctx, source)
		if !sameState(next.mission.State, next.decision.State) {
			s.notify(ctx, source)
		}
	}
	return nil
}

func (s *Server) endedRuns(current sqlite.Mission, completed map[id.Mission]finishedRun, now time.Time) []sqlite.RunEnd {
	if done, ended := completed[current.ID]; ended {
		return []sqlite.RunEnd{runEnd(current.ID, done, now)}
	}
	if _, open := current.Run.(sqlite.OpenRun); !open {
		return nil
	}
	if _, active := s.running[current.ID]; active {
		return nil
	}
	return []sqlite.RunEnd{lostRunEnd(current.ID, now)}
}

func changed(current sqlite.Mission, decision engine.Decision) bool {
	return !sameState(current.State, decision.State)
}

func sameState(a, b engine.State) bool {
	return reflect.DeepEqual(a, b)
}

func (s *Server) recordEndedRuns(ctx context.Context, ended []finishedRun) {
	now := time.Now()
	for _, done := range ended {
		batch := sqlite.Batch{RunEnds: []sqlite.RunEnd{runEnd(done.mission, done, now)}}
		if err := s.deps.Store.Commit(ctx, batch); err != nil {
			s.deps.Logger.Error("record ended run", "mission", done.mission.String(), "err", err)
		}
	}
}
