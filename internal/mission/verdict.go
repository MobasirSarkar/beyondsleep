package mission

import "github.com/MobasirSarkar/beyondsleep/internal/safetext"

type Goals []GoalVerdict

type GoalVerdict struct {
	Goal     DoneWhenLine
	Result   GoalResult
	Evidence Evidence
}

//sumtype:decl
type GoalResult interface{ isGoalResult() }

type GoalMet struct{}

type GoalUnmet struct{}

func (GoalMet) isGoalResult()   {}
func (GoalUnmet) isGoalResult() {}

type Evidence struct{ text string }

func NewEvidence(raw string) Evidence {
	return Evidence{text: safetext.Clip(safetext.Printable(raw), maxEvidenceLength)}
}

func (e Evidence) String() string {
	return e.text
}

func (g Goals) Unmet() DoneWhen {
	var unmet DoneWhen
	for _, goal := range g {
		if _, missed := goal.Result.(GoalUnmet); missed {
			unmet = append(unmet, goal.Goal)
		}
	}
	return unmet
}

const maxEvidenceLength = 1000
