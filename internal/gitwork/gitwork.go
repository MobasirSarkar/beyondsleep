package gitwork

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/proc"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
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
	Branch repo.Branch
}

type WorkspaceError struct {
	Step string
	Err  error
}

func (e *WorkspaceError) Error() string {
	return fmt.Sprintf("gitwork: %s: %v", e.Step, e.Err)
}

func (e *WorkspaceError) Unwrap() error {
	return e.Err
}

const (
	reposFolder     = "repos"
	worktreesFolder = "worktrees"
	branchPrefix    = "beyond/"
	folderMode      = 0o700
)

func NewWorkspace(git, gh, root string, env []string) (*Workspace, error) {
	if !filepath.IsAbs(root) {
		return nil, &WorkspaceError{Step: "open", Err: fmt.Errorf("state folder must be absolute: %q", root)}
	}
	for _, folder := range []string{reposFolder, worktreesFolder} {
		if err := os.MkdirAll(filepath.Join(root, folder), folderMode); err != nil {
			return nil, &WorkspaceError{Step: "create " + folder, Err: err}
		}
	}
	return &Workspace{git: git, gh: gh, root: root, env: env, locks: map[repo.Name]*sync.Mutex{}}, nil
}

func BranchFor(slug mission.Slug) (repo.Branch, error) {
	branch, err := repo.ParseBranch(branchPrefix + slug.String())
	if err != nil {
		return repo.Branch{}, &WorkspaceError{Step: "branch name", Err: err}
	}
	return branch, nil
}

func (w *Workspace) Prepare(ctx context.Context, request WorktreeRequest) (Worktree, error) {
	branch, err := BranchFor(request.Mission)
	if err != nil {
		return Worktree{}, err
	}
	lock := w.lockFor(request.Repo)
	lock.Lock()
	defer lock.Unlock()
	clone := filepath.Join(w.root, reposFolder, request.Repo.String())
	if err := w.ensureClone(ctx, clone, request.FullName); err != nil {
		return Worktree{}, err
	}
	dir := filepath.Join(w.root, worktreesFolder, request.Mission.String())
	if exists(dir) {
		return Worktree{Dir: dir, Branch: branch}, nil
	}
	if err := w.run(ctx, clone, "fetch", "--quiet", "origin", "--", request.Base.String()); err != nil {
		return Worktree{}, err
	}
	if err := w.run(ctx, clone, "worktree", "add", "-B", branch.String(), "--", dir, "origin/"+request.Base.String()); err != nil {
		return Worktree{}, err
	}
	return Worktree{Dir: dir, Branch: branch}, nil
}

func (w *Workspace) lockFor(name repo.Name) *sync.Mutex {
	w.guard.Lock()
	defer w.guard.Unlock()
	lock, present := w.locks[name]
	if !present {
		lock = &sync.Mutex{}
		w.locks[name] = lock
	}
	return lock
}

func (w *Workspace) ensureClone(ctx context.Context, clone string, fullName repo.FullName) error {
	if exists(clone) {
		return nil
	}
	_, err := proc.Output(ctx, proc.Request{Binary: w.gh, Args: []string{"repo", "clone", fullName.String(), clone}, Env: w.env})
	if err != nil {
		return &WorkspaceError{Step: "clone " + fullName.String(), Err: err}
	}
	return nil
}

func (w *Workspace) run(ctx context.Context, dir string, args ...string) error {
	_, err := proc.Output(ctx, proc.Request{Binary: w.git, Args: append([]string{"-C", dir}, args...), Env: w.env})
	if err != nil {
		return &WorkspaceError{Step: "git " + args[0], Err: err}
	}
	return nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}
