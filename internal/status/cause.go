package status

import (
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

func buildCause(cause sqlite.Cause) (Cause, error) {
	switch c := cause.(type) {
	case sqlite.UnknownCause:
		return Cause{Kind: "unknown"}, nil
	case sqlite.MissionQueued:
		return Cause{Kind: "queued"}, nil
	case sqlite.Observed:
		return observedCause(c.Observation)
	}
	return Cause{}, fmt.Errorf("status: unknown cause %T", cause)
}

func observedCause(observation engine.Observation) (Cause, error) {
	switch o := observation.(type) {
	case engine.SlotOpen:
		return Cause{Kind: "slot_open", Session: o.Session.String()}, nil
	case engine.SlotsFull:
		return Cause{Kind: "slots_full"}, nil
	case engine.PlayerActive:
		return Cause{Kind: "player_active"}, nil
	case engine.PlayerExited:
		return exitedCause(o)
	case engine.PlayerLost:
		return Cause{Kind: "player_lost"}, nil
	case engine.CIPending:
		return Cause{Kind: "ci_pending"}, nil
	case engine.CIRed:
		checks := []string{}
		for _, check := range o.Checks {
			checks = append(checks, check.String())
		}
		return Cause{Kind: "ci_red", Head: o.Head.String(), Checks: checks, LogTail: o.Log.String()}, nil
	case engine.CIGreen:
		return Cause{Kind: "ci_green", Head: o.Head.String()}, nil
	case engine.CheckpointActive:
		return Cause{Kind: "checkpoint_active"}, nil
	case engine.CheckpointPassed:
		goals, err := buildGoals(o.Goals)
		return Cause{Kind: "checkpoint_passed", Goals: goals}, err
	case engine.CheckpointFailed:
		goals, err := buildGoals(o.Goals)
		return Cause{Kind: "checkpoint_failed", Goals: goals}, err
	case engine.CheckpointLost:
		return Cause{Kind: "checkpoint_lost"}, nil
	case engine.ResumeAsked:
		return Cause{Kind: "resume_asked", Session: o.Session.String()}, nil
	case engine.DoneAsked:
		return Cause{Kind: "done_asked", PR: o.PR.Int64(), Head: o.Head.String()}, nil
	case engine.CloseAsked:
		return Cause{Kind: "close_asked"}, nil
	case engine.RestOver:
		return Cause{Kind: "rest_over"}, nil
	case engine.StillResting:
		return Cause{Kind: "still_resting"}, nil
	}
	return Cause{}, fmt.Errorf("status: unknown observation %T", observation)
}

func exitedCause(exited engine.PlayerExited) (Cause, error) {
	cause := Cause{Kind: "player_exited"}
	switch outcome := exited.Outcome.(type) {
	case engine.Finished:
		cause.Outcome = "finished"
	case engine.Crashed:
		cause.Outcome = "crashed"
	case engine.BudgetSpent:
		cause.Outcome = "budget_spent"
	case engine.BugReported:
		cause.Outcome, cause.Request = "bug_reported", outcome.Request.String()
	case engine.UsageLimited:
		cause.Outcome, cause.Until = "usage_limited", stamp(outcome.Until)
	default:
		return Cause{}, fmt.Errorf("status: unknown outcome %T", exited.Outcome)
	}
	switch opened := exited.PullRequest.(type) {
	case engine.PullRequestOpened:
		cause.PR, cause.Head = opened.PR.Int64(), opened.Head.String()
	case engine.NoPullRequest:
	default:
		return Cause{}, fmt.Errorf("status: unknown pull request %T", exited.PullRequest)
	}
	return cause, nil
}

func buildGoals(goals mission.Goals) ([]Goal, error) {
	built := []Goal{}
	for _, goal := range goals {
		var result string
		switch goal.Result.(type) {
		case mission.GoalMet:
			result = "met"
		case mission.GoalUnmet:
			result = "unmet"
		default:
			return nil, fmt.Errorf("status: unknown goal result %T", goal.Result)
		}
		built = append(built, Goal{Goal: goal.Goal.String(), Result: result, Evidence: goal.Evidence.String()})
	}
	return built, nil
}
