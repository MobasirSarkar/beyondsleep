package claude

import (
	"encoding/json/v2"
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
)

// LeftRunning reads what still runs in the session from the JSON Claude Code
// gives a Stop hook. Claude names other kinds and statuses as it grows, so
// an unknown kind counts as running work.
func LeftRunning(raw []byte) (engine.RunningWork, error) {
	var parsed stopInput
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoStopInput, err)
	}
	var work engine.RunningWork
	for _, task := range parsed.Tasks {
		if !finishedTask(task.Status) {
			work = append(work, workKind(task.Type))
		}
	}
	for range parsed.Timers {
		work = append(work, engine.WorkTimer)
	}
	return work[:min(len(work), engine.MaxRunningWork)], nil
}

func finishedTask(status string) bool {
	switch status {
	case "completed", "failed", "killed", "stopped":
		return true
	}
	return false
}

func workKind(kind string) engine.WorkKind {
	switch kind {
	case "shell":
		return engine.WorkCommand
	case "subagent":
		return engine.WorkSubagent
	case "monitor":
		return engine.WorkMonitor
	}
	return engine.WorkOther
}
