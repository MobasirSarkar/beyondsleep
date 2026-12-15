package gitwork

import (
	"sync"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

const (
	reposFolder     = "repos"
	worktreesFolder = "worktrees"
	branchPrefix    = "beyond/"
	folderMode      = 0o700
)

type Workspace struct {
	git   string
	gh    string
	root  string
	env   []string
	guard sync.Mutex
	locks map[repo.Name]*sync.Mutex
}

type WorktreeRequest struct {
	Repo     repo.Name
	FullName repo.FullName
	Base     repo.Branch
	Mission  mission.Slug
}

type Worktree struct {
	Dir    string
	Clone  string
	Branch repo.Branch
}

type WorkspaceError struct {
	Step string
	Err  error
}

//sumtype:decl
type Removal interface{ isRemoval() }

// Landed work was merged, so nothing in the worktree is needed.
type Landed struct{}

// Dropped work was closed by the owner; its branch and any uncommitted changes stay.
type Dropped struct{}
