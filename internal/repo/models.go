package repo

const maxBranchLength = 200

const commitSHALength = 40

const (
	maxOwnerLength = 39
	maxNameLength  = 100
)

const maxPRNumber = 1<<31 - 1

type Branch struct{ name string }

//sumtype:decl
type BaseBranch interface{ isBaseBranch() }

type DefaultBranch struct{}

type NamedBranch struct{ Branch Branch }

type CommitSHA struct{ hex string }

type ParseError struct {
	Input  string
	Reason string
}

type FullName struct {
	owner string
	name  string
}

type Name struct{ text string }

type PRNumber struct{ value uint32 }
