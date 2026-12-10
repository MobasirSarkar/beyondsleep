package repo

import "strings"

type FullName struct {
	owner string
	name  string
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

const (
	maxOwnerLength = 39
	maxNameLength  = 100
)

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
