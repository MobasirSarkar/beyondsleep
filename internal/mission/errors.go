package mission

import "fmt"

func (e *ParseError) Error() string {
	return fmt.Sprintf("mission: %q: %s", e.Input, e.Reason)
}
