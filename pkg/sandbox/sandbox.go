package sandbox

import "fmt"

func (e *UnavailableError) Error() string {
	return fmt.Sprintf("sandbox: cannot create a user and PID namespace: %v", e.Err)
}

func (e *UnavailableError) Unwrap() error {
	return e.Err
}
