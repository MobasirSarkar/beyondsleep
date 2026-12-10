package repo

import (
	"fmt"
	"strconv"
)

type PRNumber struct{ value uint32 }

type CommitSHA struct{ hex string }

type ParseError struct {
	Input  string
	Reason string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("repo: %q: %s", e.Input, e.Reason)
}

func ParsePRNumber(raw int64) (PRNumber, error) {
	if raw < 1 || raw > maxPRNumber {
		return PRNumber{}, &ParseError{Input: strconv.FormatInt(raw, 10), Reason: "not a pull request number"}
	}
	return PRNumber{value: uint32(raw)}, nil
}

func (n PRNumber) String() string {
	return strconv.FormatUint(uint64(n.value), 10)
}

func ParseCommitSHA(raw string) (CommitSHA, error) {
	if len(raw) != commitSHALength {
		return CommitSHA{}, &ParseError{Input: raw, Reason: "a commit SHA has 40 characters"}
	}
	for _, char := range raw {
		if !isLowerHex(char) {
			return CommitSHA{}, &ParseError{Input: raw, Reason: "a commit SHA is lowercase hex"}
		}
	}
	return CommitSHA{hex: raw}, nil
}

func (s CommitSHA) String() string {
	return s.hex
}

const (
	maxPRNumber     = 1<<31 - 1
	commitSHALength = 40
)

func isLowerHex(char rune) bool {
	return ('0' <= char && char <= '9') || ('a' <= char && char <= 'f')
}
