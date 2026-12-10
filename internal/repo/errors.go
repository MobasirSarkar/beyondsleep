package repo

import "fmt"

type ParseError struct {
	Input  string
	Reason string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("repo: %q: %s", e.Input, e.Reason)
}
