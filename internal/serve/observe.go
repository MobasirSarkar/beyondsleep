package serve

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/account"
	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func (s *Server) observe(ctx context.Context, current sqlite.Mission, completed map[id.Mission]finishedRun, free *int) (engine.Observation, error) {
	now := time.Now()
	switch state := current.State.(type) {
	case engine.Queued:
		return s.observeSlot(free, now), nil
	case engine.Playing:
		return s.observePlayer(ctx, current, completed)
	case engine.WaitingCI:
		return s.observeCI(ctx, current)
	case engine.Checkpoint:
		return s.observeCheckpoint(ctx, current, completed, now)
	case engine.Resting:
		return s.observeRest(state, now), nil
	case engine.Won, engine.Failed, engine.Stuck, engine.Closed:
		return nil, fmt.Errorf("serve: mission %s is finished and has nothing to observe", current.File.Slug)
	}
	return nil, fmt.Errorf("serve: unknown state %T", current.State)
}

func (s *Server) observeSlot(free *int, now time.Time) engine.Observation {
	if *free <= 0 || s.noAccountFree(now) {
		return engine.SlotsFull{}
	}
	*free--
	return engine.SlotOpen{Session: id.New[id.Session]()}
}

// A resting mission resumes as soon as any account has usage left; with no
// accounts to choose from, it waits for its own account's limit to lift.
func (s *Server) observeRest(state engine.Resting, now time.Time) engine.Observation {
	switch s.choose(now).(type) {
	case account.Use:
		return engine.RestOver{}
	case account.NoAccounts:
		if !now.Before(state.Until) {
			return engine.RestOver{}
		}
	case account.AllResting:
	}
	return engine.StillResting{}
}

func (s *Server) observePlayer(ctx context.Context, current sqlite.Mission, completed map[id.Mission]finishedRun) (engine.Observation, error) {
	if _, active := s.running[current.ID]; active {
		return engine.PlayerActive{}, nil
	}
	done, ended := completed[current.ID]
	if !ended {
		return engine.PlayerLost{}, nil
	}
	// A tab closed by hand stopped the player; it is resumed like a lost one, not counted as a crash.
	if _, closed := done.result.Exit.(claude.TabClosed); closed {
		return engine.PlayerLost{}, nil
	}
	outcome, err := s.outcomeOf(ctx, done)
	if err != nil {
		return nil, err
	}
	pullRequest, err := s.pullRequestOf(ctx, current)
	if err != nil {
		return nil, err
	}
	return engine.PlayerExited{Outcome: outcome, PullRequest: pullRequest}, nil
}

func (s *Server) outcomeOf(ctx context.Context, done finishedRun) (engine.Outcome, error) {
	report, err := s.deps.Store.BugReportForRun(ctx, done.run)
	if err != nil {
		return nil, err
	}
	if found, reported := report.(sqlite.BugReportFound); reported {
		return engine.BugReported{Request: found.ID}, nil
	}
	if limited, isLimited := done.usage.(claude.UsageLimitReached); isLimited {
		return engine.UsageLimited{Until: limited.Until}, nil
	}
	switch done.result.Exit.(type) {
	case claude.Finished:
		return engine.Finished{}, nil
	case claude.BudgetSpent:
		return engine.BudgetSpent{}, nil
	case claude.Crashed, claude.Stopped, claude.TabClosed:
		return engine.Crashed{}, nil
	}
	return nil, fmt.Errorf("serve: unknown exit %T", done.result.Exit)
}

func (s *Server) pullRequestOf(ctx context.Context, current sqlite.Mission) (engine.PullRequest, error) {
	target, err := s.repoOf(current)
	if err != nil {
		return nil, err
	}
	branch, err := gitwork.BranchFor(current.File.Slug)
	if err != nil {
		return nil, err
	}
	return s.deps.CI.PullRequest(ctx, target.FullName, branch)
}

func (s *Server) observeCI(ctx context.Context, current sqlite.Mission) (engine.Observation, error) {
	// A checker stopped by a moved head still holds the mission's open run until it exits.
	if _, active := s.running[current.ID]; active {
		return engine.CIPending{}, nil
	}
	waiting := current.State.(engine.WaitingCI)
	status, err := s.checksOf(ctx, current, waiting.PR)
	if err != nil {
		return nil, err
	}
	switch ci := status.(type) {
	case github.CIPending:
		return engine.CIPending{}, nil
	case github.CIPassed:
		return engine.CIGreen{Head: ci.Head}, nil
	case github.CIFailed:
		return engine.CIRed{Head: ci.Head, Checks: failedChecks(ci), Log: engine.NewCILog(s.failedLog(ctx, current, ci))}, nil
	}
	return nil, fmt.Errorf("serve: unknown CI status %T", status)
}

func (s *Server) checksOf(ctx context.Context, current sqlite.Mission, pr repo.PRNumber) (github.CIStatus, error) {
	target, err := s.repoOf(current)
	if err != nil {
		return nil, err
	}
	return s.deps.CI.Checks(ctx, target.FullName, pr)
}

func (s *Server) failedLog(ctx context.Context, current sqlite.Mission, failed github.CIFailed) string {
	var names []string
	for _, check := range failed.Checks {
		names = append(names, check.Name)
		run, isRun := check.RunID.(github.ActionsRun)
		if !isRun {
			continue
		}
		target, err := s.repoOf(current)
		if err != nil {
			continue
		}
		log, err := s.deps.CI.FailedLog(ctx, target.FullName, run)
		if err == nil {
			return log
		}
		s.deps.Logger.Warn("read failed CI log", "mission", current.File.Slug.String(), "err", err)
	}
	return "Failed checks: " + strings.Join(names, ", ")
}

// The checker judges one head. Each tick first checks that this head is still
// the pull request's and still green, so no verdict counts for a stale head.
func (s *Server) observeCheckpoint(ctx context.Context, current sqlite.Mission, completed map[id.Mission]finishedRun, now time.Time) (engine.Observation, error) {
	checking := current.State.(engine.Checkpoint)
	status, err := s.checksOf(ctx, current, checking.PR)
	if err != nil {
		return nil, err
	}
	switch ci := status.(type) {
	case github.CIPending:
		return engine.CIPending{}, nil
	case github.CIFailed:
		return engine.CIRed{Head: ci.Head, Checks: failedChecks(ci), Log: engine.NewCILog("")}, nil
	case github.CIPassed:
		if ci.Head != checking.Head {
			return engine.CIGreen{Head: ci.Head}, nil
		}
	}
	return s.checkerOutcome(current, completed, now), nil
}

func (s *Server) checkerOutcome(current sqlite.Mission, completed map[id.Mission]finishedRun, now time.Time) engine.Observation {
	if _, active := s.running[current.ID]; active {
		return engine.CheckpointActive{}
	}
	// With every account at its limit, a new checker could not run; the check
	// holds as if it ran, and starts once an account has usage left.
	if s.noAccountFree(now) {
		return engine.CheckpointActive{}
	}
	done, ended := completed[current.ID]
	if !ended {
		return engine.CheckpointLost{}
	}
	if _, limited := done.usage.(claude.UsageLimitReached); limited {
		return engine.CheckpointLost{}
	}
	verdict, err := claude.ParseVerdict(done.result.Output, current.File.DoneWhen)
	if err != nil {
		s.deps.Logger.Warn("checkpoint gave no usable verdict; running it again", "mission", current.File.Slug.String(), "err", err)
		return engine.CheckpointLost{}
	}
	switch v := verdict.(type) {
	case claude.VerdictPassed:
		return engine.CheckpointPassed{Goals: v.Goals}
	case claude.VerdictFailed:
		return engine.CheckpointFailed{Goals: v.Goals}
	}
	return engine.CheckpointLost{}
}

func failedChecks(failed github.CIFailed) engine.FailedChecks {
	checks := make(engine.FailedChecks, 0, len(failed.Checks))
	for _, check := range failed.Checks {
		checks = append(checks, engine.NewCheckName(check.Name))
	}
	return checks
}
