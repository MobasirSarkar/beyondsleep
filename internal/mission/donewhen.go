package mission

import "github.com/MobasirSarkar/beyondsleep/internal/safetext"

type DoneWhenLine struct{ text string }

type DoneWhen []DoneWhenLine

func ParseDoneWhenLine(raw string) (DoneWhenLine, error) {
	text, err := safetext.Line(raw, maxDoneWhenLineLength)
	if err != nil {
		return DoneWhenLine{}, &ParseError{Input: raw, Reason: "a done-when line: " + err.Error()}
	}
	return DoneWhenLine{text: text}, nil
}

func (l DoneWhenLine) String() string {
	return l.text
}

const maxDoneWhenLineLength = 500
