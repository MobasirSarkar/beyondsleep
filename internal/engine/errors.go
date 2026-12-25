package engine

import "fmt"

func (e *UnexpectedObservationError) Error() string {
	return fmt.Sprintf("engine: %T cannot follow state %T", e.Observation, e.State)
}

func (e *UnknownStateError) Error() string {
	return fmt.Sprintf("engine: unknown state %T", e.State)
}

func (e *MissingDeadlineError) Error() string {
	return fmt.Sprintf("engine: mission in state %T has no deadline", e.State)
}

func (e *NotDoneError) Error() string {
	return "engine: cannot mark done: " + e.Why
}

func (e *NotResumableError) Error() string {
	return "engine: cannot resume: " + e.Why
}

func (e *UnknownWorkError) Error() string {
	return fmt.Sprintf("engine: unknown background work %q", e.Kind)
}
