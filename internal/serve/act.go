package serve

import (
	"context"
	"fmt"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/prompt"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

func (newPlay) isWork()       {}
func (resumePlay) isWork()    {}
func (checkpointRun) isWork() {}

func (s *Server) prepareActions(next step, now time.Time) (step, error) {
	for _, action := range next.decision.Actions {
		start, err := pendingFor(next.mission, action)
		if err != nil {
			return step{}, err
		}
		if start == nil {
			continue
		}
		slot, err := s.freeSlot()
		if err != nil {
			return step{}, err
		}
		start.slot = slot
		start.budget = next.left
		next.starts = append(next.starts, *start)
		next.batch.RunStarts = append(next.batch.RunStarts, sqlite.RunStart{
			Run: start.run, Mission: next.mission.ID, Session: start.session, Kind: start.kind, Slot: slot, At: now,
		})
	}
	return next, nil
}

func (s *Server) freeSlot() (sqlite.PlayerSlot, error) {
	used := make(map[int64]struct{}, len(s.running))
	for _, active := range s.running {
		used[active.slot.Int64()] = struct{}{}
	}
	for number := int64(1); ; number++ {
		if _, taken := used[number]; !taken {
			return sqlite.ParseSlot(number)
		}
	}
}

func pendingFor(current sqlite.Mission, action engine.Action) (*pendingStart, error) {
	base := pendingStart{mission: current, run: id.New[id.Run](), token: newRunToken()}
	switch a := action.(type) {
	case engine.StartPlayer:
		base.session, base.kind, base.work = a.Session, sqlite.PlayRun{}, newPlay{}
		return &base, nil
	case engine.ResumePlayer:
		base.session, base.kind, base.work = a.Session, sqlite.PlayRun{}, resumePlay{message: a.Message}
		return &base, nil
	case engine.StartCheckpoint:
		base.session, base.kind, base.work = id.New[id.Session](), sqlite.CheckpointRun{}, checkpointRun{pr: a.PR, head: a.Head}
		return &base, nil
	case engine.StopPlayer, engine.StopCheckpoint:
		return nil, nil
	}
	return nil, fmt.Errorf("serve: unknown action %T", action)
}

func (s *Server) stopRuns(next step) {
	for _, action := range next.decision.Actions {
		switch action.(type) {
		case engine.StopPlayer, engine.StopCheckpoint:
			if active, present := s.running[next.mission.ID]; present {
				active.cancel()
			}
		case engine.StartPlayer, engine.ResumePlayer, engine.StartCheckpoint:
		}
	}
}

func (s *Server) launch(ctx context.Context, start pendingStart) {
	runCtx, cancel := context.WithCancel(ctx)
	s.running[start.mission.ID] = activeRun{run: start.run, kind: start.kind, slot: start.slot, token: start.token, cancel: cancel}
	s.players.Go(func() {
		defer cancel()
		result := s.play(runCtx, start)
		s.finished <- finishedRun{mission: start.mission.ID, run: start.run, kind: start.kind, result: result}
	})
}

func (s *Server) play(ctx context.Context, start pendingStart) claude.Result {
	ready, err := s.prepare(ctx, start)
	if err != nil {
		return claude.Result{Exit: claude.Crashed{Detail: err.Error()}, Cost: claude.UnknownCost{}, Output: claude.NoOutput{}}
	}
	shown := s.openView(ctx, start, ready.worktree)
	defer s.closeView(ctx, shown)
	s.showPlayingRow(ctx, start, shown)
	ready.invocation.Mirror = mirrorOf(shown)
	result, err := s.deps.Players.Run(ctx, ready.invocation, func(namespace sandbox.Namespace) {
		s.tokens.add(start.token, runRef{Mission: start.mission.ID, Run: start.run, Namespace: namespace})
	})
	if err != nil {
		return claude.Result{Exit: claude.Crashed{Detail: err.Error()}, Cost: claude.UnknownCost{}, Output: claude.NoOutput{}}
	}
	return result
}

func (s *Server) prepare(ctx context.Context, start pendingStart) (prepared, error) {
	target, err := s.repoOf(start.mission)
	if err != nil {
		return prepared{}, err
	}
	base, err := s.baseOf(ctx, start.mission.File, target)
	if err != nil {
		return prepared{}, err
	}
	worktree, err := s.deps.Worktrees.Prepare(ctx, gitwork.WorktreeRequest{Repo: target.Name, FullName: target.FullName, Base: base, Mission: start.mission.File.Slug})
	if err != nil {
		return prepared{}, err
	}
	invocation, err := s.invocationFor(invocationRequest{start: start, target: target, worktree: worktree, base: base})
	if err != nil {
		return prepared{}, err
	}
	return prepared{invocation: invocation, worktree: worktree}, nil
}

func (s *Server) invocationFor(request invocationRequest) (claude.Invocation, error) {
	start, target, worktree, base := request.start, request.target, request.worktree, request.base
	env := []string{"BEYOND_SOCKET=" + s.deps.SocketPath, "BEYOND_RUN_TOKEN=" + start.token.String()}
	budget := start.budget
	switch w := start.work.(type) {
	case newPlay:
		text, err := prompt.Play(prompt.PlayRequest{File: start.mission.File, Branch: worktree.Branch, Base: base, Zone: s.deps.Config.Zone, Left: budget})
		if err != nil {
			return claude.Invocation{}, err
		}
		packs, err := s.deps.Packs()
		if err != nil {
			return claude.Invocation{}, err
		}
		return claude.PlayInvocation(claude.PlayRequest{Session: start.session, Start: claude.NewSession{}, Dir: worktree.Dir, Prompt: text, Budget: budget, Env: env, Packs: packs})
	case resumePlay:
		text, err := prompt.Resume(prompt.ResumeRequest{Message: w.message, Left: budget})
		if err != nil {
			return claude.Invocation{}, err
		}
		packs, err := s.deps.Packs()
		if err != nil {
			return claude.Invocation{}, err
		}
		return claude.PlayInvocation(claude.PlayRequest{Session: start.session, Start: claude.ResumeSession{}, Dir: worktree.Dir, Prompt: text, Budget: budget, Env: env, Packs: packs})
	case checkpointRun:
		text := prompt.Checkpoint(prompt.CheckpointRequest{File: start.mission.File, FullName: target.FullName, PR: w.pr, Head: w.head})
		return claude.CheckpointInvocation(claude.CheckpointRequest{Session: start.session, Dir: worktree.Dir, Prompt: text, Budget: budget}), nil
	}
	return claude.Invocation{}, fmt.Errorf("serve: unknown work %T", start.work)
}

func (s *Server) repoOf(current sqlite.Mission) (config.Repo, error) {
	return s.deps.Config.Repos.Lookup(current.File.Repo)
}

func (s *Server) baseOf(ctx context.Context, file mission.File, target config.Repo) (repo.Branch, error) {
	switch b := file.Base.(type) {
	case mission.UseBranch:
		return b.Branch, nil
	case mission.UseRepoBase:
		switch r := target.Base.(type) {
		case repo.NamedBranch:
			return r.Branch, nil
		case repo.DefaultBranch:
			return s.deps.CI.DefaultBranch(ctx, target.FullName)
		}
	}
	return repo.Branch{}, fmt.Errorf("serve: no base branch for %s", file.Slug)
}

func runEnd(missionID id.Mission, done finishedRun, at time.Time) sqlite.RunEnd {
	return sqlite.RunEnd{Mission: missionID, Exit: exitOf(done.result.Exit), Cost: costOf(done.result.Cost), At: at}
}

func lostRunEnd(missionID id.Mission, at time.Time) sqlite.RunEnd {
	return sqlite.RunEnd{Mission: missionID, Exit: sqlite.ExitStopped{}, Cost: sqlite.UnknownCost{}, At: at}
}

func exitOf(exit claude.Exit) sqlite.RunExit {
	switch exit.(type) {
	case claude.Finished:
		return sqlite.ExitFinished{}
	case claude.BudgetSpent:
		return sqlite.ExitBudgetSpent{}
	case claude.Stopped:
		return sqlite.ExitStopped{}
	case claude.Crashed:
		return sqlite.ExitCrashed{}
	}
	return sqlite.ExitCrashed{}
}

func costOf(cost claude.Cost) sqlite.Cost {
	switch c := cost.(type) {
	case claude.KnownCost:
		return sqlite.KnownCost{USD: c.Total}
	case claude.UnknownCost:
		return sqlite.UnknownCost{}
	}
	return sqlite.UnknownCost{}
}
