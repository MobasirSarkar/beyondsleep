package repo

type CommitSHA struct{ hex string }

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

const commitSHALength = 40

func isLowerHex(char rune) bool {
	return ('0' <= char && char <= '9') || ('a' <= char && char <= 'f')
}
