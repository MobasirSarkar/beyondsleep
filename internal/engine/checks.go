package engine

import "github.com/MobasirSarkar/beyondsleep/internal/safetext"

type FailedChecks []CheckName

type CheckName struct{ text string }

func NewCheckName(raw string) CheckName {
	return CheckName{text: safetext.Clip(safetext.Printable(raw), maxCheckNameLength)}
}

func (c CheckName) String() string {
	return c.text
}

const maxCheckNameLength = 200
