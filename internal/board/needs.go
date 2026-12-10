package board

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

//sumtype:decl
type NeedKind interface{ isNeedKind() }

type BugReport struct{ Request string }

type OutOfLives struct{ Unmet []string }

type Stuck struct{ Reason string }

func (BugReport) isNeedKind()  {}
func (OutOfLives) isNeedKind() {}
func (Stuck) isNeedKind()      {}

type Need struct {
	Mission status.Mission
	Kind    NeedKind
	Since   time.Time
}

func Needs(missions []status.Mission, events []status.Event) []Need {
	since := map[string]time.Time{}
	for _, event := range events {
		at, err := time.Parse(time.RFC3339, event.At)
		if err != nil {
			continue
		}
		if last, seen := since[event.Mission]; !seen || at.After(last) {
			since[event.Mission] = at
		}
	}
	var needs []Need
	for _, mission := range missions {
		kind, needed := needOf(mission)
		if !needed {
			continue
		}
		needs = append(needs, Need{Mission: mission, Kind: kind, Since: since[mission.ID]})
	}
	slices.SortStableFunc(needs, func(a, b Need) int {
		return cmp.Or(b.Since.Compare(a.Since), strings.Compare(b.Mission.ID, a.Mission.ID))
	})
	return needs
}

func NeedName(kind NeedKind) string {
	switch kind.(type) {
	case BugReport:
		return "Bug report"
	case OutOfLives:
		return "Out of lives"
	case Stuck:
		return "Stuck"
	}
	return "Stuck"
}

func StuckReason(reason string) string {
	switch reason {
	case "no_pull_request":
		return "The player ended without opening a pull request."
	case "crashed":
		return "The player crashed."
	case "budget_spent":
		return "The mission used up its limit."
	case "bug_reported":
		return "The player reported a broken setup."
	case "deadline":
		return "The deadline passed."
	}
	return "The mission stopped: " + reason
}

func needOf(mission status.Mission) (NeedKind, bool) {
	switch mission.State.Name {
	case "failed":
		return OutOfLives{Unmet: mission.State.Unmet}, true
	case "stuck":
		if mission.State.Reason == "bug_reported" {
			return BugReport{Request: mission.BugReport}, true
		}
		return Stuck{Reason: mission.State.Reason}, true
	}
	return nil, false
}
