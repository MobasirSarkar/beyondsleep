package serve

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

// done ends a mission whose work the owner merged by hand. The pull request
// must be merged and come from the mission's own branch, so won still means
// the mission's branch landed.
func (s *Server) done(ctx context.Context, request doneRequest) Response {
	current, err := s.deps.Store.MissionBySlug(ctx, request.slug)
	if _, missing := errors.AsType[*sqlite.NotFoundError](err); missing {
		return failure("no mission is called " + request.slug.String())
	}
	if err != nil {
		s.deps.Logger.Error("done: read mission", "mission", request.slug.String(), "err", err)
		return failure("could not read the mission")
	}
	target, err := s.repoOf(current)
	if err != nil {
		return failure(err.Error())
	}
	branch, err := gitwork.BranchFor(current.File.Slug)
	if err != nil {
		return failure(err.Error())
	}
	state, err := s.deps.CI.PRState(ctx, target.FullName, request.pr)
	if err != nil {
		s.deps.Logger.Error("done: read pull request", "mission", request.slug.String(), "pr", request.pr.String(), "err", err)
		return failure("could not read pull request #" + request.pr.String())
	}
	var merged github.PRMerged
	switch st := state.(type) {
	case github.PRNotMerged:
		return failure(fmt.Sprintf("pull request #%s is %s, not merged", request.pr, st.State))
	case github.PRMerged:
		merged = st
	}
	if merged.Branch != branch {
		return failure(fmt.Sprintf("pull request #%s comes from %s, not the mission's branch %s", request.pr, merged.Branch, branch))
	}
	now := time.Now()
	asked := engine.DoneAsked{PR: request.pr, Head: merged.Head, Note: request.note}
	decision, err := engine.Decide(engine.Input{State: current.State, Lives: current.LivesLeft, Deadline: current.File.Deadline, Observation: asked, Now: now})
	if refused, isRefused := errors.AsType[*engine.NotDoneError](err); isRefused {
		return failure("cannot mark done: " + refused.Why)
	}
	if err != nil {
		return failure(err.Error())
	}
	next := step{mission: current, decision: decision}
	next.batch.Changes = []sqlite.Change{{Mission: current.ID, Expected: current.Version, State: decision.State, LivesLeft: decision.Lives, Cause: asked, At: now}}
	if err := s.commit(ctx, next); err != nil {
		s.deps.Logger.Error("done: commit", "mission", request.slug.String(), "err", err)
		return failure("could not record it; check the mission and try again")
	}
	return Response{Status: StatusOK, Message: fmt.Sprintf("%s is won with pull request #%s", request.slug, request.pr)}
}

// close ends a mission in any state but closed, with no pull request needed.
// A running player or checker is stopped; the cleanup removes the worktree
// later and keeps the branch.
func (s *Server) close(ctx context.Context, request closeRequest) Response {
	current, err := s.deps.Store.MissionBySlug(ctx, request.slug)
	if _, missing := errors.AsType[*sqlite.NotFoundError](err); missing {
		return failure("no mission is called " + request.slug.String())
	}
	if err != nil {
		s.deps.Logger.Error("close: read mission", "mission", request.slug.String(), "err", err)
		return failure("could not read the mission")
	}
	now := time.Now()
	asked := engine.CloseAsked{Note: request.note}
	decision, err := engine.Decide(engine.Input{State: current.State, Lives: current.LivesLeft, Deadline: current.File.Deadline, Observation: asked, Now: now})
	if refused, isRefused := errors.AsType[*engine.NotDoneError](err); isRefused {
		return failure("cannot close: " + refused.Why)
	}
	if err != nil {
		return failure(err.Error())
	}
	next := step{mission: current, decision: decision}
	next.batch.Changes = []sqlite.Change{{Mission: current.ID, Expected: current.Version, State: decision.State, LivesLeft: decision.Lives, Cause: asked, At: now}}
	if err := s.commit(ctx, next); err != nil {
		s.deps.Logger.Error("close: commit", "mission", request.slug.String(), "err", err)
		return failure("could not record it; check the mission and try again")
	}
	return Response{Status: StatusOK, Message: request.slug.String() + " is closed"}
}
