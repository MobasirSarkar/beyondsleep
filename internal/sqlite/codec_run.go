package sqlite

import "fmt"

const unknownCost = "unknown"

func encodeRunKind(kind RunKind) (string, error) {
	switch kind.(type) {
	case PlayRun:
		return "play", nil
	case CheckpointRun:
		return "checkpoint", nil
	}
	return "", &StoreError{Operation: "encode run kind", Err: fmt.Errorf("unknown run kind %T", kind)}
}

func decodeRunKind(raw string) (RunKind, error) {
	switch raw {
	case "play":
		return PlayRun{}, nil
	case "checkpoint":
		return CheckpointRun{}, nil
	}
	return nil, fmt.Errorf("unknown run kind %q", raw)
}

func encodeExit(exit RunExit) (string, error) {
	switch exit.(type) {
	case ExitFinished:
		return "finished", nil
	case ExitCrashed:
		return "crashed", nil
	case ExitBudgetSpent:
		return "budget_spent", nil
	case ExitStopped:
		return "stopped", nil
	}
	return "", &StoreError{Operation: "encode exit", Err: fmt.Errorf("unknown exit %T", exit)}
}

func encodeCost(cost Cost) (string, error) {
	switch c := cost.(type) {
	case KnownCost:
		return c.USD.String(), nil
	case UnknownCost:
		return unknownCost, nil
	}
	return "", &StoreError{Operation: "encode cost", Err: fmt.Errorf("unknown cost %T", cost)}
}

func decodeSlot(number int64) (Slot, error) {
	if number == 0 {
		return NoSlot{}, nil
	}
	return ParseSlot(number)
}
