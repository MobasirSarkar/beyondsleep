package serve

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/dirusers"
)

// The serve loop owns running players, so a resume is handed to it. If the loop
// is busy with a tick, nothing happens and the owner is told to try again.
func (s *Server) askResume(ctx context.Context, request resumeRequest) Response {
	ask := resumeAsk{request: request, reply: make(chan Response, 1)}
	wait := time.NewTimer(resumeWait)
	defer wait.Stop()
	select {
	case s.resumes <- ask:
		return <-ask.reply
	case <-wait.C:
		return failure("beyond serve is busy with a tick; try again in a minute")
	case <-ctx.Done():
		return failure("beyond serve is stopping")
	}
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
	now := time.Now()
	asked := engine.ResumeAsked{Session: session.Session, Note: request.note}
	decision, err := engine.Decide(engine.Input{State: current.State, Lives: current.LivesLeft, Deadline: current.File.Deadline, Observation: asked, Now: now})
	if refused, isRefused := errors.AsType[*engine.NotResumableError](err); isRefused {
		return failure("cannot resume: " + refused.Why)
	}
	if err != nil {
		return failure(err.Error())
	}
	next := step{mission: current, decision: decision}
	next.batch.Changes = []sqlite.Change{{Mission: current.ID, Expected: current.Version, State: decision.State, LivesLeft: decision.Lives, Cause: asked, At: now}}
	if next, err = s.prepareActions(next, now); err != nil {
		return failure(err.Error())
	}
	if err := s.commit(ctx, next); err != nil {
		s.deps.Logger.Error("resume: commit", "mission", request.slug.String(), "err", err)
		return failure("could not record the resume; check the mission and try again")
	}
	return Response{Status: StatusOK, Message: fmt.Sprintf("resumed %s; %s lives left", request.slug, decision.Lives)}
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
