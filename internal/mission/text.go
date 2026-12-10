package mission

import "github.com/MobasirSarkar/beyondsleep/pkg/safetext"

func ParseTitle(raw string) (Title, error) {
	text, err := safetext.Line(raw, maxTitleLength)
	if err != nil {
		return Title{}, &ParseError{Input: raw, Reason: "a title: " + err.Error()}
	}
	return Title{text: text}, nil
}

func (t Title) String() string {
	return t.text
}

func ParseText(raw string) (Text, error) {
	text, err := safetext.Block(raw, maxTextLength)
	if err != nil {
		return Text{}, &ParseError{Input: raw, Reason: "a section: " + err.Error()}
	}
	return Text{text: text}, nil
}

func (t Text) String() string {
	return t.text
}
