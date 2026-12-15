package sqlite

import (
	"encoding/json/v2"
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

func encodeCause(observation engine.Observation) (string, string, error) {
	tag, data, err := causeRow(observation)
	if err != nil {
		return "", "", err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return "", "", &StoreError{Operation: "encode cause", Err: err}
	}
	return tag, string(encoded), nil
}

func causeRow(observation engine.Observation) (string, causeData, error) {
	switch o := observation.(type) {
	case engine.SlotOpen:
		return "slot_open", causeData{Session: o.Session.String()}, nil
	case engine.SlotsFull:
		return "slots_full", causeData{}, nil
	case engine.PlayerActive:
		return "player_active", causeData{}, nil
	case engine.PlayerExited:
		return playerExitedRow(o)
	case engine.PlayerLost:
		return "player_lost", causeData{}, nil
	case engine.CIPending:
		return "ci_pending", causeData{}, nil
	case engine.CIRed:
		return "ci_red", causeData{Head: o.Head.String(), Checks: checkTexts(o.Checks), LogTail: o.Log.Tail(logTailLimit)}, nil
	case engine.CIGreen:
		return "ci_green", causeData{Head: o.Head.String()}, nil
	case engine.CheckpointActive:
		return "checkpoint_active", causeData{}, nil
	case engine.CheckpointPassed:
		goals, err := goalRows(o.Goals)
		return "checkpoint_passed", causeData{Goals: goals}, err
	case engine.CheckpointFailed:
		goals, err := goalRows(o.Goals)
		return "checkpoint_failed", causeData{Goals: goals}, err
	case engine.CheckpointLost:
		return "checkpoint_lost", causeData{}, nil
	case engine.ResumeAsked:
		return "resume_asked", causeData{Session: o.Session.String(), Note: o.Note.String(), Budget: o.Budget.String()}, nil
	case engine.DoneAsked:
		return "done_asked", causeData{PR: o.PR.Int64(), Head: o.Head.String(), Note: o.Note.String()}, nil
	case engine.CloseAsked:
		return "close_asked", causeData{Note: o.Note.String()}, nil
	case engine.RestOver:
		return "rest_over", causeData{}, nil
	case engine.StillResting:
		return "still_resting", causeData{}, nil
	}
	return "", causeData{}, &StoreError{Operation: "encode cause", Err: fmt.Errorf("unknown observation %T", observation)}
}

func playerExitedRow(exited engine.PlayerExited) (string, causeData, error) {
	var data causeData
	switch outcome := exited.Outcome.(type) {
	case engine.Finished:
		data.Outcome = "finished"
	case engine.Crashed:
		data.Outcome = "crashed"
	case engine.BudgetSpent:
		data.Outcome = "budget_spent"
	case engine.BugReported:
		data.Outcome, data.Request = "bug_reported", outcome.Request.String()
	case engine.UsageLimited:
		data.Outcome, data.Until = "usage_limited", formatTime(outcome.Until)
	default:
		return "", causeData{}, &StoreError{Operation: "encode cause", Err: fmt.Errorf("unknown outcome %T", exited.Outcome)}
	}
	switch opened := exited.PullRequest.(type) {
	case engine.PullRequestOpened:
		data.PR, data.Head = opened.PR.Int64(), opened.Head.String()
	case engine.NoPullRequest:
	default:
		return "", causeData{}, &StoreError{Operation: "encode cause", Err: fmt.Errorf("unknown pull request %T", exited.PullRequest)}
	}
	return "player_exited", data, nil
}

func goalRows(goals mission.Goals) ([]goalData, error) {
	rows := make([]goalData, 0, len(goals))
	for _, goal := range goals {
		var result string
		switch goal.Result.(type) {
		case mission.GoalMet:
			result = "met"
		case mission.GoalUnmet:
			result = "unmet"
		default:
			return nil, &StoreError{Operation: "encode goal", Err: fmt.Errorf("unknown goal result %T", goal.Result)}
		}
		rows = append(rows, goalData{Goal: goal.Goal.String(), Result: result, Evidence: goal.Evidence.String()})
	}
	return rows, nil
}

func checkTexts(checks engine.FailedChecks) []string {
	texts := make([]string, 0, len(checks))
	for _, check := range checks {
		texts = append(texts, check.String())
	}
	return texts
}

func decodeCause(tag, raw string) (Cause, error) {
	switch tag {
	case causeUnknown:
		return UnknownCause{}, nil
	case causeQueued:
		return MissionQueued{}, nil
	}
	var data causeData
	if err := json.Unmarshal([]byte(raw), &data, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	observation, err := decodeObservation(tag, data)
	if err != nil {
		return nil, err
	}
	return Observed{Observation: observation}, nil
}

func decodeObservation(tag string, data causeData) (engine.Observation, error) {
	switch tag {
	case "slot_open":
		session, err := id.Parse[id.Session](data.Session)
		return engine.SlotOpen{Session: session}, err
	case "slots_full":
		return engine.SlotsFull{}, nil
	case "player_active":
		return engine.PlayerActive{}, nil
	case "player_exited":
		return decodePlayerExited(data)
	case "player_lost":
		return engine.PlayerLost{}, nil
	case "ci_pending":
		return engine.CIPending{}, nil
	case "ci_red":
		head, err := repo.ParseCommitSHA(data.Head)
		return engine.CIRed{Head: head, Checks: checkNames(data.Checks), Log: engine.NewCILog(data.LogTail)}, err
	case "ci_green":
		head, err := repo.ParseCommitSHA(data.Head)
		return engine.CIGreen{Head: head}, err
	case "checkpoint_active":
		return engine.CheckpointActive{}, nil
	case "checkpoint_passed":
		goals, err := decodeGoals(data.Goals)
		return engine.CheckpointPassed{Goals: goals}, err
	case "checkpoint_failed":
		goals, err := decodeGoals(data.Goals)
		return engine.CheckpointFailed{Goals: goals}, err
	case "checkpoint_lost":
		return engine.CheckpointLost{}, nil
	case "resume_asked":
		return decodeResumeAsked(data)
	case "done_asked":
		return decodeDoneAsked(data)
	case "close_asked":
		note, err := mission.ParseText(data.Note)
		return engine.CloseAsked{Note: note}, err
	case "rest_over":
		return engine.RestOver{}, nil
	case "still_resting":
		return engine.StillResting{}, nil
	}
	return nil, fmt.Errorf("unknown cause %q", tag)
}

func decodePlayerExited(data causeData) (engine.Observation, error) {
	var outcome engine.Outcome
	switch data.Outcome {
	case "finished":
		outcome = engine.Finished{}
	case "crashed":
		outcome = engine.Crashed{}
	case "budget_spent":
		outcome = engine.BudgetSpent{}
	case "bug_reported":
		request, err := id.Parse[id.Request](data.Request)
		if err != nil {
			return nil, err
		}
		outcome = engine.BugReported{Request: request}
	case "usage_limited":
		until, err := parseTime(data.Until)
		if err != nil {
			return nil, err
		}
		outcome = engine.UsageLimited{Until: until}
	default:
		return nil, fmt.Errorf("unknown outcome %q", data.Outcome)
	}
	if data.PR == 0 {
		return engine.PlayerExited{Outcome: outcome, PullRequest: engine.NoPullRequest{}}, nil
	}
	pr, head, err := decodePullRequest(stateData{PR: data.PR, Head: data.Head})
	if err != nil {
		return nil, err
	}
	return engine.PlayerExited{Outcome: outcome, PullRequest: engine.PullRequestOpened{PR: pr, Head: head}}, nil
}

func decodeGoals(rows []goalData) (mission.Goals, error) {
	goals := make(mission.Goals, 0, len(rows))
	for _, row := range rows {
		line, err := mission.ParseDoneWhenLine(row.Goal)
		if err != nil {
			return nil, err
		}
		var result mission.GoalResult
		switch row.Result {
		case "met":
			result = mission.GoalMet{}
		case "unmet":
			result = mission.GoalUnmet{}
		default:
			return nil, fmt.Errorf("unknown goal result %q", row.Result)
		}
		goals = append(goals, mission.GoalVerdict{Goal: line, Result: result, Evidence: mission.NewEvidence(row.Evidence)})
	}
	return goals, nil
}

func checkNames(texts []string) engine.FailedChecks {
	checks := make(engine.FailedChecks, 0, len(texts))
	for _, text := range texts {
		checks = append(checks, engine.NewCheckName(text))
	}
	return checks
}

func decodeResumeAsked(data causeData) (engine.Observation, error) {
	session, err := id.Parse[id.Session](data.Session)
	if err != nil {
		return nil, err
	}
	note, err := mission.ParseText(data.Note)
	if err != nil {
		return nil, err
	}
	budget, err := money.ParseCost(data.Budget)
	return engine.ResumeAsked{Session: session, Note: note, Budget: budget}, err
}

func decodeDoneAsked(data causeData) (engine.Observation, error) {
	pr, err := repo.ParsePRNumber(data.PR)
	if err != nil {
		return nil, err
	}
	head, err := repo.ParseCommitSHA(data.Head)
	if err != nil {
		return nil, err
	}
	note, err := mission.ParseText(data.Note)
	return engine.DoneAsked{PR: pr, Head: head, Note: note}, err
}
