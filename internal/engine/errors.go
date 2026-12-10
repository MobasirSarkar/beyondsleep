package engine

import "fmt"

type UnexpectedObservationError struct {
	State       State
	Observation Observation
}

func (e *UnexpectedObservationError) Error() string {
	return fmt.Sprintf("engine: %T cannot follow state %T", e.Observation, e.State)
}

type UnknownStateError struct{ State State }

func (e *UnknownStateError) Error() string {
	return fmt.Sprintf("engine: unknown state %T", e.State)
}

type MissingDeadlineError struct{ State State }

func (e *MissingDeadlineError) Error() string {
	return fmt.Sprintf("engine: mission in state %T has no deadline", e.State)
}
