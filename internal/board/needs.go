package board

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

func (BugReport) isNeedKind() {}
func (Stuck) isNeedKind()     {}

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
	case "still_red":
		return "CI is still red and the player pushed no fix."
	}
	return "The mission stopped: " + reason
}

func needOf(mission status.Mission) (NeedKind, bool) {
	switch mission.State.Name {
	case "stuck":
		if mission.State.Reason == "bug_reported" {
			return BugReport{Request: mission.BugReport}, true
		}
		return Stuck{Reason: mission.State.Reason}, true
	}
	return nil, false
}
