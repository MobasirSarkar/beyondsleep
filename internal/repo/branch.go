package repo

import "strings"

type Branch struct{ name string }

//sumtype:decl
type BaseBranch interface{ isBaseBranch() }

type DefaultBranch struct{}

type NamedBranch struct{ Branch Branch }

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

const maxBranchLength = 200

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
