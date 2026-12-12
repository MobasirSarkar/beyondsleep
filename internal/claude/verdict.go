package claude

import (
	"encoding/json/v2"
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
)

func (VerdictPassed) isVerdict() {}
func (VerdictFailed) isVerdict() {}

func (e *VerdictError) Error() string {
	return "checkpoint verdict: " + e.Reason
}

func ParseVerdict(output Output, doneWhen mission.DoneWhen) (Verdict, error) {
	structured, present := output.(StructuredOutput)
	if !present {
		return nil, &VerdictError{Reason: "the checkpoint returned no structured output"}
	}
	var parsed struct {
		Lines []verdictLine `json:"lines"`
	}
	if err := json.Unmarshal(structured.JSON, &parsed, json.RejectUnknownMembers(true)); err != nil {
		return nil, &VerdictError{Reason: err.Error()}
	}
	return judge(parsed.Lines, doneWhen)
}

func judge(lines []verdictLine, doneWhen mission.DoneWhen) (Verdict, error) {
	if len(lines) != len(doneWhen) {
		return nil, &VerdictError{Reason: fmt.Sprintf("judged %d lines, the mission has %d", len(lines), len(doneWhen))}
	}
	seen := make(map[int]struct{}, len(lines))
	goals := make(mission.Goals, len(doneWhen))
	for _, line := range lines {
		if line.Index < 0 || line.Index >= len(doneWhen) {
			return nil, &VerdictError{Reason: fmt.Sprintf("line index %d is out of range", line.Index)}
		}
		if _, duplicate := seen[line.Index]; duplicate {
			return nil, &VerdictError{Reason: fmt.Sprintf("line %d judged twice", line.Index)}
		}
		seen[line.Index] = struct{}{}
		if line.Verdict == "unverified" {
			return nil, &VerdictError{Reason: fmt.Sprintf("line %d could not be checked: %s", line.Index, line.Evidence)}
		}
		result, err := goalResult(line.Verdict)
		if err != nil {
			return nil, err
		}
		goals[line.Index] = mission.GoalVerdict{Goal: doneWhen[line.Index], Result: result, Evidence: mission.NewEvidence(line.Evidence)}
	}
	if len(goals.Unmet()) == 0 {
		return VerdictPassed{Goals: goals}, nil
	}
	return VerdictFailed{Goals: goals}, nil
}

func goalResult(verdict string) (mission.GoalResult, error) {
	switch verdict {
	case "met":
		return mission.GoalMet{}, nil
	case "unmet":
		return mission.GoalUnmet{}, nil
	}
	return nil, &VerdictError{Reason: fmt.Sprintf("unknown verdict %q", verdict)}
}
