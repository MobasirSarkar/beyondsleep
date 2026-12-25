package engine

import (
	"fmt"
	"slices"
	"strings"
)

var (
	WorkCommand  = WorkKind{name: "command"}
	WorkSubagent = WorkKind{name: "subagent"}
	WorkMonitor  = WorkKind{name: "monitor"}
	WorkTimer    = WorkKind{name: "timer"}
	WorkOther    = WorkKind{name: "other task"}
)

var workKinds = []WorkKind{WorkSubagent, WorkCommand, WorkMonitor, WorkTimer, WorkOther}

func ParseWorkKind(raw string) (WorkKind, error) {
	kind := WorkKind{name: raw}
	if !slices.Contains(workKinds, kind) {
		return WorkKind{}, &UnknownWorkError{Kind: raw}
	}
	return kind, nil
}

func (k WorkKind) String() string {
	return k.name
}

// String counts the work by kind, such as "5 subagents, 1 monitor".
func (w RunningWork) String() string {
	var parts []string
	for _, kind := range workKinds {
		count := 0
		for _, running := range w {
			if running == kind {
				count++
			}
		}
		switch count {
		case 0:
		case 1:
			parts = append(parts, "1 "+kind.name)
		default:
			parts = append(parts, fmt.Sprintf("%d %ss", count, kind.name))
		}
	}
	return strings.Join(parts, ", ")
}
