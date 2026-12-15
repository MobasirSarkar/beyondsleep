package serve

import (
	"context"
	"os"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

// cleanUp removes the worktrees of missions that ended for good: won with the
// pull request merged, or closed by the owner. A won pull request still open
// keeps its worktree for the owner's review; failed and stuck missions keep
// theirs to resume.
func (s *Server) cleanUp(ctx context.Context, now time.Time) {
	if now.Sub(s.cleaned) < cleanupEvery {
		return
	}
	s.cleaned = now
	list, err := s.deps.Store.EndedMissions(ctx)
	if err != nil {
		s.deps.Logger.Warn("clean up: read ended missions", "err", err)
		return
	}
	for _, ended := range list.Missions {
		if _, running := s.running[ended.ID]; running {
			continue
		}
		if _, err := os.Stat(s.deps.Worktrees.Dir(ended.File.Slug)); err != nil {
			continue
		}
		how, ready := s.removalOf(ctx, ended)
		if !ready {
			continue
		}
		target, err := s.repoOf(ended)
		if err != nil {
			s.deps.Logger.Warn("clean up", "mission", ended.File.Slug.String(), "err", err)
			continue
		}
		if err := s.deps.Worktrees.Remove(ctx, target.Name, ended.File.Slug, how); err != nil {
			s.deps.Logger.Warn("clean up: worktree kept", "mission", ended.File.Slug.String(), "err", err)
			continue
		}
		s.deps.Logger.Info("clean up: worktree removed", "mission", ended.File.Slug.String())
	}
}

func (s *Server) removalOf(ctx context.Context, ended sqlite.Mission) (gitwork.Removal, bool) {
	switch state := ended.State.(type) {
	case engine.Closed:
		return gitwork.Dropped{}, true
	case engine.Won:
		target, err := s.repoOf(ended)
		if err != nil {
			return nil, false
		}
		pr, err := s.deps.CI.PRState(ctx, target.FullName, state.PR)
		if err != nil {
			s.deps.Logger.Warn("clean up: read pull request", "mission", ended.File.Slug.String(), "err", err)
			return nil, false
		}
		_, merged := pr.(github.PRMerged)
		return gitwork.Landed{}, merged
	case engine.Queued, engine.Playing, engine.WaitingCI, engine.Checkpoint, engine.Failed, engine.Stuck, engine.Resting:
	}
	return nil, false
}
