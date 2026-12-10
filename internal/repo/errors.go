package repo

import "fmt"

func (e *ParseError) Error() string {
	return fmt.Sprintf("repo: %q: %s", e.Input, e.Reason)
}
