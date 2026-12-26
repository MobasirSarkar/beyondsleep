package baserepo

import (
	"errors"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

const (
	configPath   = "beyond.yaml"
	examplePath  = "missions/drafts/example.md"
	sampleRepos  = "  - name: api\n    github: your-org/api\n    base: main\n"
	sampleTarget = "repo: api\n"
	folderMode   = 0o750
	fileMode     = 0o600
)

var (
	ErrNoRepo   = errors.New("name at least one repo")
	ErrNotEmpty = errors.New("the folder already has files; choose a new or empty folder")
)

// Request creates a base repo in Dir whose missions can work on Repos.
type Request struct {
	Dir   string
	Repos []repo.FullName
}

type entry struct {
	name     repo.Name
	fullName repo.FullName
}

type SameNameError struct {
	First  repo.FullName
	Second repo.FullName
}

// TemplateError means the template and this package no longer fit together.
type TemplateError struct{ Path string }
