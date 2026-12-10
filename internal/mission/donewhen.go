package mission

import (
	"strings"
	"unicode"
)

type DoneWhenLine struct{ text string }

type DoneWhen []DoneWhenLine

func ParseDoneWhenLine(raw string) (DoneWhenLine, error) {
	text := strings.TrimSpace(raw)
	if len(text) == 0 || len(text) > maxDoneWhenLineLength {
		return DoneWhenLine{}, &ParseError{Input: raw, Reason: "a done-when line has 1 to 500 characters"}
	}
	if strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return DoneWhenLine{}, &ParseError{Input: raw, Reason: "a done-when line has no control characters"}
	}
	return DoneWhenLine{text: text}, nil
}

func (l DoneWhenLine) String() string {
	return l.text
}

const maxDoneWhenLineLength = 500
