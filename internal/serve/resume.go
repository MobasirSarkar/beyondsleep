package serve

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/dirusers"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

// The serve loop owns running players, so an owner's request is handed to it.
// If the loop is busy with a tick, nothing happens and the owner is told to try again.
func (s *Server) askLoop(ctx context.Context, request ownerRequest) Response {
	ask := ownerAsk{request: request, reply: make(chan Response, 1)}
	wait := time.NewTimer(askWait)
	defer wait.Stop()
	select {
	case s.asks <- ask:
		return <-ask.reply
	case <-wait.C:
		return failure("beyond serve is busy with a tick; try again in a minute")
	case <-ctx.Done():
		return failure("beyond serve is stopping")
	}
}

func (s *Server) handleOwner(ctx context.Context, request ownerRequest) Response {
	switch r := request.(type) {
	case resumeRequest:
		return s.resume(ctx, r)
	case doneRequest:
		return s.done(ctx, r)
	case closeRequest:
		return s.close(ctx, r)
	}
	return failure("unknown request")
}

func (s *Server) resume(ctx context.Context, request resumeRequest) Response {
	current, err := s.deps.Store.MissionBySlug(ctx, request.slug)
	if _, missing := errors.AsType[*sqlite.NotFoundError](err); missing {
		return failure("no mission is called " + request.slug.String())
	}
	if err != nil {
		s.deps.Logger.Error("resume: read mission", "mission", request.slug.String(), "err", err)
		return failure("could not read the mission")
	}
	found, err := s.deps.Store.LastPlaySession(ctx, current.ID)
	if err != nil {
		s.deps.Logger.Error("resume: read session", "mission", request.slug.String(), "err", err)
		return failure("could not read the mission's last session")
	}
	session, hasSession := found.(sqlite.SessionFound)
	if !hasSession {
		return failure("the mission has no player session to resume")
	}
	if refusal, busy := s.folderInUse(request); busy {
		return refusal
	}
	total, raised, err := budgetFor(current, request.budget)
	if err != nil {
		return failure(err.Error())
	}
	lives, err := livesFor(current, request.lives)
	if err != nil {
		return failure(err.Error())
	}
	now := time.Now()
	deadline, moved, err := s.deadlineFor(current, request.deadline, now)
	if err != nil {
		return failure(err.Error())
	}
	spent, err := s.deps.Store.MissionSpend(ctx, current.ID)
	if err != nil {
		s.deps.Logger.Error("resume: read spend", "mission", request.slug.String(), "err", err)
		return failure("could not read what the mission has spent")
	}
	asked := engine.ResumeAsked{Session: session.Session, Note: request.note, Budget: total}
	left := total.Minus(spent)
	decision, err := engine.Decide(engine.Input{State: current.State, Lives: lives, Deadline: deadline, Left: left, Observation: asked, Now: now})
	if refused, isRefused := errors.AsType[*engine.NotResumableError](err); isRefused {
		return failure("cannot resume: " + refused.Why)
	}
	if err != nil {
		return failure(err.Error())
	}
	next := step{mission: current, left: left, decision: decision}
	next.batch.Changes = []sqlite.Change{{Mission: current.ID, Expected: current.Version, State: decision.State, LivesLeft: decision.Lives, Cause: asked, At: now}}
	next.batch.NewBudgets = raised
	next.batch.Deadlines = moved
	if next, err = s.prepareActions(next, now); err != nil {
		return failure(err.Error())
	}
	if err := s.commit(ctx, next); err != nil {
		s.deps.Logger.Error("resume: commit", "mission", request.slug.String(), "err", err)
		return failure("could not record the resume; check the mission and try again")
	}
	return Response{Status: StatusOK, Message: fmt.Sprintf("resumed %s; %s lives and $%s of $%s left, due %s", request.slug, decision.Lives, left, total, deadline.Time().In(s.deps.Config.Zone.Location()).Format("Mon 15:04"))}
}

func (s *Server) deadlineFor(current sqlite.Mission, change deadlineChange, now time.Time) (mission.Deadline, []sqlite.NewDeadline, error) {
	switch c := change.(type) {
	case keepDeadline:
		return current.File.Deadline, nil, nil
	case moveDeadline:
		by, err := mission.ResolveBy(c.by, now, s.deps.Config.Zone)
		if err != nil {
			return mission.Deadline{}, nil, fmt.Errorf("--by %w", err)
		}
		return by, []sqlite.NewDeadline{{Mission: current.ID, Deadline: by}}, nil
	}
	return mission.Deadline{}, nil, fmt.Errorf("serve: unknown deadline change %T", change)
}

func budgetFor(current sqlite.Mission, change budgetChange) (money.USD, []sqlite.NewBudget, error) {
	switch c := change.(type) {
	case keepBudget:
		return current.File.Budget, nil, nil
	case raiseBudget:
		if !current.File.Budget.Less(c.total) {
			return money.USD{}, nil, fmt.Errorf("--budget must be more than the current $%s", current.File.Budget)
		}
		return c.total, []sqlite.NewBudget{{Mission: current.ID, Budget: c.total}}, nil
	}
	return money.USD{}, nil, fmt.Errorf("serve: unknown budget change %T", change)
}

func livesFor(current sqlite.Mission, change livesChange) (mission.Lives, error) {
	switch c := change.(type) {
	case keepLives:
		return current.LivesLeft, nil
	case setLives:
		if c.lives.Int64() <= current.LivesLeft.Int64() {
			return mission.Lives{}, fmt.Errorf("--lives must be more than the %s left", current.LivesLeft)
		}
		return c.lives, nil
	}
	return mission.Lives{}, fmt.Errorf("serve: unknown lives change %T", change)
}

// Two players in one worktree would overwrite each other's work, and a session
// resumed by hand outside Beyond is invisible to it.
func (s *Server) folderInUse(request resumeRequest) (Response, bool) {
	dir := s.deps.Worktrees.Dir(request.slug)
	use, err := s.deps.Folders.Find(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return Response{}, false
	}
	if err != nil {
		return failure("could not check the worktree: " + err.Error()), true
	}
	switch user := use.(type) {
	case dirusers.UsedBy:
		return failure(fmt.Sprintf("process %d works in %s: %s. Stop it, then resume", user.PID, dir, user.Command)), true
	case dirusers.Unused:
		return Response{}, false
	}
	return failure("could not check the worktree"), true
}
