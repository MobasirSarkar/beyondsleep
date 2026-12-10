package mission

import "github.com/MobasirSarkar/beyondsleep/pkg/safetext"

type Slug struct{ text string }

func ParseSlug(raw string) (Slug, error) {
	if err := safetext.CheckSlug(raw); err != nil {
		return Slug{}, &ParseError{Input: raw, Reason: "a mission name: " + err.Error()}
	}
	return Slug{text: raw}, nil
}

func (s Slug) String() string {
	return s.text
}
