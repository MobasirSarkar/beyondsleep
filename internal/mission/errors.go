package mission

import "fmt"

type ParseError struct {
	Input  string
	Reason string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("mission: %q: %s", e.Input, e.Reason)
}
