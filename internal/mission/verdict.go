package mission

import "github.com/MobasirSarkar/beyondsleep/pkg/safetext"

func (GoalMet) isGoalResult()   {}
func (GoalUnmet) isGoalResult() {}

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
