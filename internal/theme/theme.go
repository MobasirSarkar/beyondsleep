package theme

import (
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/internal/safetext"
)

type Key int

const (
	Base Key = iota
	Arena
	Mission
	Player
	Checkpoint
	Lives
	Win
	Boss
	Recap
	Bug
	keyCount
)

type Word struct{ text string }

type Theme struct{ words [keyCount]Word }

type ParseError struct {
	Input  string
	Reason string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("theme: %q: %s", e.Input, e.Reason)
}

func Missions() Theme {
	return build(missionWords)
}

func Plain() Theme {
	return build(plainWords)
}

func Named(raw string) (Theme, error) {
	switch raw {
	case "missions":
		return Missions(), nil
	case "plain":
		return Plain(), nil
	}
	return Theme{}, &ParseError{Input: raw, Reason: `use "missions", "plain" or a map of words`}
}

func (t Theme) With(key Key, word Word) Theme {
	t.words[key] = word
	return t
}

func (t Theme) Word(key Key) Word {
	return t.words[key]
}

func ParseKey(raw string) (Key, error) {
	for key, name := range keyNames {
		if name == raw {
			return Key(key), nil
		}
	}
	return 0, &ParseError{Input: raw, Reason: "unknown theme key"}
}

func KeyNames() []string {
	return keyNames[:]
}

func (k Key) String() string {
	return keyNames[k]
}

func ParseWord(raw string) (Word, error) {
	text, err := safetext.Line(raw, maxWordLength)
	if err != nil {
		return Word{}, &ParseError{Input: raw, Reason: err.Error()}
	}
	return Word{text: text}, nil
}

func (w Word) String() string {
	return w.text
}

const maxWordLength = 40

var keyNames = [keyCount]string{"base", "arena", "mission", "player", "checkpoint", "lives", "win", "boss", "recap", "bug"}

var missionWords = [keyCount]string{"Base", "Arena", "Mission", "Player", "Checkpoint", "Lives", "Win", "Boss level", "Daily recap", "Bug report"}

var plainWords = [keyCount]string{"Home", "Sandbox", "Goal", "Agent", "Final check", "Retries", "Done", "Approval", "Morning report", "Setup problem"}

func build(words [keyCount]string) Theme {
	var theme Theme
	for key, text := range words {
		theme.words[key] = Word{text: text}
	}
	return theme
}
