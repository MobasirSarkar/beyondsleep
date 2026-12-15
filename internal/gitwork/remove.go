package gitwork

import (
	"context"
	"errors"

	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
)

func (Landed) isRemoval()  {}
func (Dropped) isRemoval() {}

// Remove deletes a mission's worktree. A worktree already gone is no error.
// Landed work is on the base branch, so the worktree and local branch go even
// with changes left in them. Dropped work keeps its branch, and a worktree
// with uncommitted changes stays: git refuses and Remove returns that error.
func (w *Workspace) Remove(ctx context.Context, name repo.Name, slug mission.Slug, how Removal) error {
	branch, err := BranchFor(slug)
	if err != nil {
		return err
	}
	lock := w.lockFor(name)
	lock.Lock()
	defer lock.Unlock()
	clone := w.Clone(name)
	if !exists(clone) {
		return nil
	}
	args := []string{"worktree", "remove"}
	if _, landed := how.(Landed); landed {
		args = append(args, "--force", "--force")
	}
	if dir := w.Dir(slug); exists(dir) {
		if err := w.run(ctx, clone, append(args, "--", dir)...); err != nil {
			return err
		}
	}
	if err := w.run(ctx, clone, "worktree", "prune"); err != nil {
		return err
	}
	switch how.(type) {
	case Landed:
		return w.deleteBranch(ctx, clone, branch)
	case Dropped:
	}
	return nil
}

func (w *Workspace) deleteBranch(ctx context.Context, clone string, branch repo.Branch) error {
	_, err := proc.Output(ctx, proc.Request{Binary: w.git, Args: []string{"-C", clone, "rev-parse", "--verify", "--quiet", "refs/heads/" + branch.String()}, Env: w.env})
	if _, missing := errors.AsType[*proc.ExitError](err); missing {
		return nil
	}
	if err != nil {
		return &WorkspaceError{Step: "git rev-parse", Err: err}
	}
	return w.run(ctx, clone, "branch", "-D", "--", branch.String())
}
