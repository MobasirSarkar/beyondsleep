package boss

import (
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/slug"
)

type ID struct{ name string }

type ParseError struct{ Err error }

func (e *ParseError) Error() string {
	return fmt.Sprintf("boss level id: %v", e.Err)
}

func (e *ParseError) Unwrap() error {
	return e.Err
}

func ParseID(raw string) (ID, error) {
	if err := slug.Check(raw); err != nil {
		return ID{}, &ParseError{Err: err}
	}
	return ID{name: raw}, nil
}

func (i ID) String() string {
	return i.name
}
