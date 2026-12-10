package theme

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

const maxWordLength = 40

type Key int

type Word struct{ text string }

type Theme struct{ words [keyCount]Word }

type ParseError struct {
	Input  string
	Reason string
}
