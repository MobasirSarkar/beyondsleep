package repo

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/pkg/safetext"
)

func ParseName(raw string) (Name, error) {
	if err := safetext.CheckSlug(raw); err != nil {
		return Name{}, &ParseError{Input: raw, Reason: "a repo name: " + err.Error()}
	}
	return Name{text: raw}, nil
}

func (n Name) String() string {
	return n.text
}

func ParseFullName(raw string) (FullName, error) {
	owner, name, found := strings.Cut(raw, "/")
	if !found || !isOwner(owner) || !isRepoName(name) {
		return FullName{}, &ParseError{Input: raw, Reason: "use owner/name as on GitHub"}
	}
	return FullName{owner: owner, name: name}, nil
}

func (f FullName) String() string {
	return f.owner + "/" + f.name
}

func (f FullName) Owner() string {
	return f.owner
}

func (f FullName) Name() string {
	return f.name
}

func isOwner(raw string) bool {
	return len(raw) > 0 && len(raw) <= maxOwnerLength && raw[0] != '-' &&
		strings.IndexFunc(raw, func(char rune) bool { return !isAlphaNumeric(char) && char != '-' }) < 0
}

func isRepoName(raw string) bool {
	return len(raw) > 0 && len(raw) <= maxNameLength && raw != "." && raw != ".." && raw[0] != '-' &&
		strings.IndexFunc(raw, func(char rune) bool { return !isAlphaNumeric(char) && !strings.ContainsRune("._-", char) }) < 0
}

func isAlphaNumeric(char rune) bool {
	return ('a' <= char && char <= 'z') || ('A' <= char && char <= 'Z') || ('0' <= char && char <= '9')
}

func (DefaultBranch) isBaseBranch() {}
func (NamedBranch) isBaseBranch()   {}

func ParseBranch(raw string) (Branch, error) {
	if !isBranchName(raw) {
		return Branch{}, &ParseError{Input: raw, Reason: "use a branch name of a-z, A-Z, 0-9, . _ - / that does not start with - or /"}
	}
	return Branch{name: raw}, nil
}

func (b Branch) String() string {
	return b.name
}

func isBranchName(raw string) bool {
	if len(raw) == 0 || len(raw) > maxBranchLength || raw[0] == '-' || raw[0] == '/' || raw[0] == '.' {
		return false
	}
	if strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, ".") || strings.HasSuffix(raw, ".lock") {
		return false
	}
	if strings.Contains(raw, "..") || strings.Contains(raw, "//") || strings.Contains(raw, "/.") || strings.Contains(raw, "@{") {
		return false
	}
	return strings.IndexFunc(raw, func(char rune) bool { return !isAlphaNumeric(char) && !strings.ContainsRune("._-/", char) }) < 0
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

func isLowerHex(char rune) bool {
	return ('0' <= char && char <= '9') || ('a' <= char && char <= 'f')
}

func ParsePRNumber(raw int64) (PRNumber, error) {
	if raw < 1 || raw > maxPRNumber {
		return PRNumber{}, &ParseError{Input: strconv.FormatInt(raw, 10), Reason: "not a pull request number"}
	}
	return PRNumber{value: uint32(raw)}, nil
}

func (n PRNumber) Int64() int64 {
	return int64(n.value)
}

func (n PRNumber) String() string {
	return strconv.FormatUint(uint64(n.value), 10)
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("repo: %q: %s", e.Input, e.Reason)
}
