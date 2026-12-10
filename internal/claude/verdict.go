package claude

import (
	"encoding/json/v2"
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
)

//sumtype:decl
type Verdict interface{ isVerdict() }

type VerdictPassed struct{}

type VerdictFailed struct{ Unmet mission.DoneWhen }

func (VerdictPassed) isVerdict() {}
func (VerdictFailed) isVerdict() {}

type VerdictError struct{ Reason string }

func (e *VerdictError) Error() string {
	return "checkpoint verdict: " + e.Reason
}

type verdictLine struct {
	Index    int    `json:"index"`
	Verdict  string `json:"verdict"`
	Evidence string `json:"evidence"`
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
	var unmet mission.DoneWhen
	for _, line := range lines {
		if line.Index < 0 || line.Index >= len(doneWhen) {
			return nil, &VerdictError{Reason: fmt.Sprintf("line index %d is out of range", line.Index)}
		}
		if _, duplicate := seen[line.Index]; duplicate {
			return nil, &VerdictError{Reason: fmt.Sprintf("line %d judged twice", line.Index)}
		}
		seen[line.Index] = struct{}{}
		switch line.Verdict {
		case "met":
		case "unmet":
			unmet = append(unmet, doneWhen[line.Index])
		default:
			return nil, &VerdictError{Reason: fmt.Sprintf("unknown verdict %q", line.Verdict)}
		}
	}
	if len(unmet) == 0 {
		return VerdictPassed{}, nil
	}
	return VerdictFailed{Unmet: unmet}, nil
}
