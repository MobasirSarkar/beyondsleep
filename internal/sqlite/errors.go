package sqlite

import (
	"fmt"
)

func (e *VersionConflictError) Error() string {
	return fmt.Sprintf("sqlite: mission %s changed since version %d", e.Mission, e.Expected.number)
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("sqlite: %s not found", e.What)
}

func (e *CorruptRowError) Error() string {
	return fmt.Sprintf("sqlite: corrupt row %s in %s: %v", e.Row, e.Table, e.Err)
}

func (e *CorruptRowError) Unwrap() error {
	return e.Err
}

func (e *StoreError) Error() string {
	return fmt.Sprintf("sqlite: %s: %v", e.Operation, e.Err)
}

func (e *StoreError) Unwrap() error {
	return e.Err
}
