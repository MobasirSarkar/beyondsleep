package repo

import "github.com/MobasirSarkar/beyondsleep/pkg/safetext"

type Name struct{ text string }

func ParseName(raw string) (Name, error) {
	if err := safetext.CheckSlug(raw); err != nil {
		return Name{}, &ParseError{Input: raw, Reason: "a repo name: " + err.Error()}
	}
	return Name{text: raw}, nil
}

func (n Name) String() string {
	return n.text
}
