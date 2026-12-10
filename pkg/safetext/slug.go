package safetext

import "fmt"

type SlugError struct {
	Input  string
	Reason string
}

func (e *SlugError) Error() string {
	return fmt.Sprintf("%q: %s", e.Input, e.Reason)
}

func CheckSlug(raw string) error {
	if len(raw) == 0 || len(raw) > maxSlugLength {
		return &SlugError{Input: raw, Reason: "use 1 to 64 characters"}
	}
	if raw[0] == '-' || raw[len(raw)-1] == '-' {
		return &SlugError{Input: raw, Reason: "cannot start or end with -"}
	}
	for index, char := range raw {
		if !slugRune(char) || (char == '-' && raw[index-1] == '-') {
			return &SlugError{Input: raw, Reason: "use a-z, 0-9 and single -"}
		}
	}
	return nil
}

const maxSlugLength = 64

func slugRune(char rune) bool {
	return ('a' <= char && char <= 'z') || ('0' <= char && char <= '9') || char == '-'
}
