package slug

import "fmt"

type ParseError struct {
	Input  string
	Reason string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("%q: %s", e.Input, e.Reason)
}

func Check(raw string) error {
	if len(raw) == 0 || len(raw) > maxLength {
		return &ParseError{Input: raw, Reason: "use 1 to 64 characters"}
	}
	if raw[0] == '-' || raw[len(raw)-1] == '-' {
		return &ParseError{Input: raw, Reason: "cannot start or end with -"}
	}
	for index, char := range raw {
		if !isAllowed(char) || (char == '-' && raw[index-1] == '-') {
			return &ParseError{Input: raw, Reason: "use a-z, 0-9 and single -"}
		}
	}
	return nil
}

const maxLength = 64

func isAllowed(char rune) bool {
	return ('a' <= char && char <= 'z') || ('0' <= char && char <= '9') || char == '-'
}
