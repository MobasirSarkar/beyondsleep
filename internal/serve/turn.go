package serve

import (
	"context"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func (turnRunning) isTurnState() {}
func (turnOver) isTurnState()    {}
func (turnWaiting) isTurnState() {}

func (p *pane) turnEnded(work engine.RunningWork) {
	p.markTurn(func(seen turnMark) turnMark {
		return turnMark{ended: seen.ended + 1, state: turnOver{work: work}}
	})
}

func (p *pane) turnStarted() {
	p.markTurn(func(seen turnMark) turnMark {
		return turnMark{ended: seen.ended, state: turnRunning{}}
	})
}

func (p *pane) markTurn(change func(turnMark) turnMark) {
	for {
		seen := p.turn.Load()
		next := change(*seen)
		if p.turn.CompareAndSwap(seen, &next) {
			p.notify()
			return
		}
	}
}

// endsRun says whether the turn that just ended is the last of its run. With
// work still running and nothing to show, the run stays open and Claude wakes
// by itself. An open pull request ends the run whatever still runs: players
// leave pollers behind that never end.
func (s *Server) endsRun(ctx context.Context, turn paneTurn) bool {
	seen := turn.pane.turn.Load()
	over, isOver := seen.state.(turnOver)
	if !isOver || seen.ended <= turn.turns {
		return false
	}
	if len(over.work) == 0 {
		return true
	}
	shown, err := s.hasSomethingToShow(ctx, turn)
	if err != nil {
		s.deps.Logger.Warn("read what the turn left; asking again", "mission", turn.mission.File.Slug.String(), "err", err)
		return false
	}
	if shown {
		return true
	}
	turn.pane.turn.CompareAndSwap(seen, &turnMark{ended: seen.ended, state: turnWaiting(over)})
	return false
}

func (s *Server) hasSomethingToShow(ctx context.Context, turn paneTurn) (bool, error) {
	report, err := s.deps.Store.BugReportForRun(ctx, turn.run)
	if err != nil {
		return false, err
	}
	if _, reported := report.(sqlite.BugReportFound); reported {
		return true, nil
	}
	pullRequest, err := s.pullRequestOf(ctx, turn.mission)
	if err != nil {
		return false, err
	}
	_, opened := pullRequest.(engine.PullRequestOpened)
	return opened, nil
}

func (s *Server) observeRunning(missionID id.Mission) engine.Observation {
	held, inTab := s.panes.byMission(missionID)
	if !inTab {
		return engine.PlayerActive{}
	}
	switch state := held.turn.Load().state.(type) {
	case turnWaiting:
		return engine.PlayerWaiting{Work: state.work}
	case turnRunning, turnOver:
	}
	return engine.PlayerActive{}
}
