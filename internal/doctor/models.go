package doctor

import (
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/config"
)

const (
	checkTimeout = 20 * time.Second
	noteBytes    = 300
	configFile   = "beyond.yaml"
	mainRef      = "origin/main"
	fixLogin     = "gh auth login"
)

// Request names the base repo to look at and the programs a player needs.
// Sandbox reports whether players can run on this machine.
type Request struct {
	Base    string
	Load    func() (config.Config, error)
	Packs   func(config.Config) error
	Sandbox error
	Env     []string
	Git     string
	GH      string
	Claude  string
	Python  string
}

type Check struct {
	Name   string
	Result Result
}

//sumtype:decl
type Result interface{ isResult() }

type Passed struct{ Note string }

// Warned means a mission can run, but the owner should know.
type Warned struct {
	Problem string
	Advice  string
}

// Broken means missions fail until Fix is done.
type Broken struct {
	Problem string
	Fix     string
}

type repoView struct {
	DefaultBranch string    `json:"default_branch"`
	Permissions   repoRight `json:"permissions"`
}

type repoRight struct {
	Push bool `json:"push"`
}

type branchView struct {
	Protected bool `json:"protected"`
}

type workflowsView struct {
	Total int `json:"total_count"`
}

type claudeView struct {
	LoggedIn bool `json:"loggedIn"`
}
