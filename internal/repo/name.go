package repo

import "github.com/MobasirSarkar/beyondsleep/internal/slug"

type Name struct{ text string }

func ParseName(raw string) (Name, error) {
	if err := slug.Check(raw); err != nil {
		return Name{}, &ParseError{Input: raw, Reason: "a repo name: " + err.Error()}
	}
	return Name{text: raw}, nil
}

func (n Name) String() string {
	return n.text
}
