package engine

import "github.com/MobasirSarkar/beyondsleep/pkg/safetext"

func NewCheckName(raw string) CheckName {
	return CheckName{text: safetext.Clip(safetext.Printable(raw), maxCheckNameLength)}
}

func (c CheckName) String() string {
	return c.text
}
