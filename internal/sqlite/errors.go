package sqlite

import (
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/id"
)

type VersionConflictError struct {
	Mission  id.Mission
	Expected Version
}

func (e *VersionConflictError) Error() string {
	return fmt.Sprintf("sqlite: mission %s changed since version %d", e.Mission, e.Expected.number)
}

type NotFoundError struct{ What string }

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("sqlite: %s not found", e.What)
}

type CorruptRowError struct {
	Table string
	Row   string
	Err   error
}

func (e *CorruptRowError) Error() string {
	return fmt.Sprintf("sqlite: corrupt row %s in %s: %v", e.Row, e.Table, e.Err)
}

func (e *CorruptRowError) Unwrap() error {
	return e.Err
}

type StoreError struct {
	Operation string
	Err       error
}

func (e *StoreError) Error() string {
	return fmt.Sprintf("sqlite: %s: %v", e.Operation, e.Err)
}

func (e *StoreError) Unwrap() error {
	return e.Err
}
