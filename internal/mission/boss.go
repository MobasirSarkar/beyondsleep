package mission

import (
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/pkg/safetext"
)

type BossID struct{ name string }

type BossError struct{ Err error }

func (e *BossError) Error() string {
	return fmt.Sprintf("boss level id: %v", e.Err)
}

func (e *BossError) Unwrap() error {
	return e.Err
}

func ParseBossID(raw string) (BossID, error) {
	if err := safetext.CheckSlug(raw); err != nil {
		return BossID{}, &BossError{Err: err}
	}
	return BossID{name: raw}, nil
}

func (i BossID) String() string {
	return i.name
}
