package sqlite

import (
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

func encodeState(state engine.State) (string, string, error) {
	tag, data, err := stateRow(state)
	if err != nil {
		return "", "", err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return "", "", &StoreError{Operation: "encode state", Err: err}
	}
	return tag, string(encoded), nil
}

func stateRow(state engine.State) (string, stateData, error) {
	switch s := state.(type) {
	case engine.Queued:
		return "queued", stateData{Since: formatTime(s.Since)}, nil
	case engine.Playing:
		return "playing", stateData{Session: s.Session.String(), Since: formatTime(s.Since)}, nil
	case engine.Waiting:
		return "waiting", stateData{Session: s.Session.String(), Since: formatTime(s.Since), Work: workNames(s.Work)}, nil
	case engine.WaitingCI:
		return "waiting_ci", stateData{Session: s.Session.String(), PR: s.PR.Int64(), Head: s.Head.String()}, nil
	case engine.Won:
		return "won", stateData{PR: s.PR.Int64(), Head: s.Head.String()}, nil
	case engine.Stuck:
		return stuckRow(s.Reason)
	case engine.Resting:
		return "resting", stateData{Session: s.Session.String(), Until: formatTime(s.Until)}, nil
	case engine.Closed:
		return "closed", stateData{Note: s.Note.String()}, nil
	}
	return "", stateData{}, &StoreError{Operation: "encode state", Err: fmt.Errorf("unknown state %T", state)}
}

func stuckRow(reason engine.StuckReason) (string, stateData, error) {
	switch r := reason.(type) {
	case engine.StuckNoPullRequest:
		return "stuck", stateData{Reason: "no_pull_request"}, nil
	case engine.StuckCrashed:
		return "stuck", stateData{Reason: "crashed"}, nil
	case engine.StuckBudgetSpent:
		return "stuck", stateData{Reason: "budget_spent"}, nil
	case engine.StuckBugReported:
		return "stuck", stateData{Reason: "bug_reported", Request: r.Request.String()}, nil
	case engine.StuckDeadline:
		return "stuck", stateData{Reason: "deadline", At: formatTime(r.At)}, nil
	case engine.StuckStillRed:
		return "stuck", stateData{Reason: "still_red", Head: r.Head.String()}, nil
	}
	return "", stateData{}, &StoreError{Operation: "encode state", Err: fmt.Errorf("unknown stuck reason %T", reason)}
}

func decodeState(tag, raw string) (engine.State, error) {
	var data stateData
	if err := json.Unmarshal([]byte(raw), &data, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	switch tag {
	case "queued":
		since, err := parseTime(data.Since)
		return engine.Queued{Since: since}, err
	case "playing":
		return decodePlaying(data)
	case "waiting":
		return decodeWaiting(data)
	case "waiting_ci":
		return decodeWaitingCI(data)
	case "won":
		pr, head, err := decodePullRequest(data)
		return engine.Won{PR: pr, Head: head}, err
	case "stuck":
		return decodeStuck(data)
	case "resting":
		return decodeResting(data)
	case "closed":
		note, err := mission.ParseText(data.Note)
		return engine.Closed{Note: note}, err
	}
	return nil, fmt.Errorf("unknown state tag %q", tag)
}

func decodePlaying(data stateData) (engine.State, error) {
	session, err := id.Parse[id.Session](data.Session)
	if err != nil {
		return nil, err
	}
	since, err := parseTime(data.Since)
	if err != nil {
		return nil, err
	}
	return engine.Playing{Session: session, Since: since}, nil
}

func decodeWaiting(data stateData) (engine.State, error) {
	session, err := id.Parse[id.Session](data.Session)
	if err != nil {
		return nil, err
	}
	since, err := parseTime(data.Since)
	if err != nil {
		return nil, err
	}
	work, err := decodeWork(data.Work)
	if err != nil {
		return nil, err
	}
	return engine.Waiting{Session: session, Since: since, Work: work}, nil
}

func workNames(work engine.RunningWork) []string {
	var names []string
	for _, kind := range work {
		names = append(names, kind.String())
	}
	return names
}

func decodeWork(names []string) (engine.RunningWork, error) {
	var work engine.RunningWork
	for _, name := range names {
		kind, err := engine.ParseWorkKind(name)
		if err != nil {
			return nil, err
		}
		work = append(work, kind)
	}
	return work, nil
}

func decodeResting(data stateData) (engine.State, error) {
	session, err := id.Parse[id.Session](data.Session)
	if err != nil {
		return nil, err
	}
	until, err := parseTime(data.Until)
	if err != nil {
		return nil, err
	}
	return engine.Resting{Session: session, Until: until}, nil
}

func decodeWaitingCI(data stateData) (engine.State, error) {
	session, err := id.Parse[id.Session](data.Session)
	if err != nil {
		return nil, err
	}
	pr, head, err := decodePullRequest(data)
	if err != nil {
		return nil, err
	}
	return engine.WaitingCI{Session: session, PR: pr, Head: head}, nil
}

func decodePullRequest(data stateData) (repo.PRNumber, repo.CommitSHA, error) {
	pr, err := repo.ParsePRNumber(data.PR)
	if err != nil {
		return repo.PRNumber{}, repo.CommitSHA{}, err
	}
	head, err := repo.ParseCommitSHA(data.Head)
	return pr, head, err
}

func decodeStuck(data stateData) (engine.State, error) {
	switch data.Reason {
	case "no_pull_request":
		return engine.Stuck{Reason: engine.StuckNoPullRequest{}}, nil
	case "crashed":
		return engine.Stuck{Reason: engine.StuckCrashed{}}, nil
	case "budget_spent":
		return engine.Stuck{Reason: engine.StuckBudgetSpent{}}, nil
	case "bug_reported":
		request, err := id.Parse[id.Request](data.Request)
		return engine.Stuck{Reason: engine.StuckBugReported{Request: request}}, err
	case "deadline":
		at, err := parseTime(data.At)
		return engine.Stuck{Reason: engine.StuckDeadline{At: at}}, err
	case "still_red":
		head, err := repo.ParseCommitSHA(data.Head)
		return engine.Stuck{Reason: engine.StuckStillRed{Head: head}}, err
	}
	return nil, fmt.Errorf("unknown stuck reason %q", data.Reason)
}

func doneWhenTexts(doneWhen mission.DoneWhen) []string {
	texts := make([]string, 0, len(doneWhen))
	for _, line := range doneWhen {
		texts = append(texts, line.String())
	}
	return texts
}

func parseDoneWhen(texts []string) (mission.DoneWhen, error) {
	doneWhen := make(mission.DoneWhen, 0, len(texts))
	for _, text := range texts {
		line, err := mission.ParseDoneWhenLine(text)
		if err != nil {
			return nil, err
		}
		doneWhen = append(doneWhen, line)
	}
	return doneWhen, nil
}

func formatTime(at time.Time) string {
	return at.UTC().Format(timeLayout)
}

func parseTime(raw string) (time.Time, error) {
	return time.Parse(timeLayout, raw)
}
