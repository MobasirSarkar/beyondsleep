package safetext

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type ParseError struct {
	Input  string
	Reason string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("%q: %s", shorten(e.Input), e.Reason)
}

func Line(raw string, limit int) (string, error) {
	text := strings.TrimSpace(raw)
	if len(text) == 0 || len(text) > limit {
		return "", &ParseError{Input: raw, Reason: fmt.Sprintf("use 1 to %d characters", limit)}
	}
	if strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return "", &ParseError{Input: raw, Reason: "no control characters"}
	}
	return text, checkUTF8(raw, text)
}

func Block(raw string, limit int) (string, error) {
	text := strings.TrimSpace(raw)
	if len(text) > limit {
		return "", &ParseError{Input: raw, Reason: fmt.Sprintf("use at most %d characters", limit)}
	}
	if strings.IndexFunc(text, isForbiddenInBlock) >= 0 {
		return "", &ParseError{Input: raw, Reason: "no control characters except new lines and tabs"}
	}
	return text, checkUTF8(raw, text)
}

func checkUTF8(raw, text string) error {
	if !utf8.ValidString(text) {
		return &ParseError{Input: raw, Reason: "not valid UTF-8"}
	}
	return nil
}

func isForbiddenInBlock(char rune) bool {
	return unicode.IsControl(char) && char != '\n' && char != '\t'
}

func shorten(raw string) string {
	const shown = 60
	if len(raw) <= shown {
		return raw
	}
	return raw[:shown] + "…"
}

func Printable(raw string) string {
	return strings.Map(func(char rune) rune {
		if char == utf8.RuneError || isForbiddenInBlock(char) || isBidiControl(char) {
			return '?'
		}
		return char
	}, strings.ToValidUTF8(raw, "?"))
}

func isBidiControl(char rune) bool {
	return unicode.Is(unicode.Bidi_Control, char)
}
