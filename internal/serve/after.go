package serve

import (
	"context"
	"errors"

	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

func (ownBase) isStartPoint() {}
func (stackOn) isStartPoint() {}
func (waitFor) isStartPoint() {}

func (parentNotWon) isParentStanding() {}
func (parentOpen) isParentStanding()   {}
func (parentDone) isParentStanding()   {}

// startPointOf says where a mission with an after list starts. It waits until
// every mission it names is won. A won mission in the same repo whose pull
// request is still open becomes its base, so the new work stacks on it; two
// such missions wait, because a branch has one base.
func (s *Server) startPointOf(ctx context.Context, current sqlite.Mission) (startPoint, error) {
	var waiting, open []mission.Slug
	for _, slug := range current.File.After {
		parent, err := s.deps.Store.MissionBySlug(ctx, slug)
		if _, missing := errors.AsType[*sqlite.NotFoundError](err); missing {
			waiting = append(waiting, slug)
			continue
		}
		if err != nil {
			return nil, err
		}
		merged, err := s.mergedOrElsewhere(ctx, current, parent)
		if err != nil {
			return nil, err
		}
		switch merged.(type) {
		case parentNotWon:
			waiting = append(waiting, slug)
		case parentOpen:
			open = append(open, slug)
		case parentDone:
		}
	}
	if len(waiting) > 0 {
		return waitFor{missions: waiting}, nil
	}
	switch len(open) {
	case 0:
		return ownBase{}, nil
	case 1:
		branch, err := gitwork.BranchFor(open[0])
		if err != nil {
			return nil, err
		}
		return stackOn{parent: open[0], branch: branch}, nil
	}
	return waitFor{missions: open}, nil
}

// waitsForOthers holds a queued mission back, without taking a player slot,
// until the missions in its after list let it start.
func (s *Server) waitsForOthers(ctx context.Context, current sqlite.Mission) (bool, error) {
	if _, queued := current.State.(engine.Queued); !queued || len(current.File.After) == 0 {
		return false, nil
	}
	point, err := s.startPointOf(ctx, current)
	if err != nil {
		return false, err
	}
	_, waits := point.(waitFor)
	return waits, nil
}

// A parent in another repo shares no code, so its win is enough.
func (s *Server) mergedOrElsewhere(ctx context.Context, current, parent sqlite.Mission) (parentStanding, error) {
	won, isWon := parent.State.(engine.Won)
	if !isWon {
		return parentNotWon{}, nil
	}
	if parent.File.Repo != current.File.Repo {
		return parentDone{}, nil
	}
	merged, err := s.parentMerge(ctx, parent, won)
	if err != nil {
		return nil, err
	}
	if _, isMerged := merged.(github.PRMerged); isMerged {
		return parentDone{}, nil
	}
	return parentOpen{}, nil
}

func (s *Server) parentMerge(ctx context.Context, parent sqlite.Mission, won engine.Won) (github.PRState, error) {
	target, err := s.repoOf(parent)
	if err != nil {
		return nil, err
	}
	return s.deps.CI.PRState(ctx, target.FullName, won.PR)
}

// baseFor is the branch a mission's worktree starts from.
func (s *Server) baseFor(ctx context.Context, current sqlite.Mission, target config.Repo) (repo.Branch, error) {
	point, err := s.startPointOf(ctx, current)
	if err != nil {
		return repo.Branch{}, err
	}
	switch p := point.(type) {
	case stackOn:
		return p.branch, nil
	case ownBase, waitFor:
	}
	return s.baseOf(ctx, current.File, target)
}

// greenOrStacked turns green CI into a win, unless the pull request is stacked
// on another mission's branch: then it waits for that mission to merge, and
// once it has, the player moves the pull request onto the mission's own base.
func (s *Server) greenOrStacked(ctx context.Context, current sqlite.Mission, waiting engine.WaitingCI, head repo.CommitSHA) (engine.Observation, error) {
	green := engine.CIGreen{Head: head}
	if len(current.File.After) == 0 {
		return green, nil
	}
	target, err := s.repoOf(current)
	if err != nil {
		return nil, err
	}
	base, err := s.deps.CI.Base(ctx, target.FullName, waiting.PR)
	if err != nil {
		return nil, err
	}
	parentSlug, stacked := s.parentOf(current, base)
	if !stacked {
		return green, nil
	}
	parent, err := s.deps.Store.MissionBySlug(ctx, parentSlug)
	if err != nil {
		return nil, err
	}
	won, isWon := parent.State.(engine.Won)
	if !isWon {
		return engine.ParentOpen{}, nil
	}
	state, err := s.parentMerge(ctx, parent, won)
	if err != nil {
		return nil, err
	}
	merged, isMerged := state.(github.PRMerged)
	if !isMerged {
		return engine.ParentOpen{}, nil
	}
	onto, err := s.baseOf(ctx, current.File, target)
	if err != nil {
		return nil, err
	}
	return engine.ParentMerged{Parent: parentSlug, Head: merged.Head, Onto: onto}, nil
}

func (s *Server) parentOf(current sqlite.Mission, base repo.Branch) (mission.Slug, bool) {
	for _, slug := range current.File.After {
		branch, err := gitwork.BranchFor(slug)
		if err == nil && branch == base {
			return slug, true
		}
	}
	return mission.Slug{}, false
}
