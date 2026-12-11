package orca

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"

	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
)

func (e *ViewError) Error() string {
	return fmt.Sprintf("orca: %s: %v", e.Step, e.Err)
}

func (e *ViewError) Unwrap() error {
	return e.Err
}

func NewViewer(cli, beyond string, env []string) *Viewer {
	return &Viewer{cli: cli, beyond: beyond, env: env}
}

func (v *Viewer) Open(ctx context.Context, request OpenRequest) (Terminal, error) {
	// Orca types --command into a login shell, so every word must need no quoting.
	for _, word := range []string{v.beyond, request.Log, request.Clone, request.Worktree} {
		if !safeWord.MatchString(word) {
			return Terminal{}, &ViewError{Step: "check paths", Err: fmt.Errorf("unsafe path %q", word)}
		}
	}
	repoID, err := v.repo(ctx, request.Clone)
	if err != nil {
		return Terminal{}, err
	}
	created, err := v.call(ctx, "create terminal", "terminal", "create",
		"--worktree", "id:"+repoID+"::"+request.Worktree,
		"--title", request.Title,
		"--command", v.beyond+" watch "+request.Log)
	if err != nil {
		return Terminal{}, err
	}
	if !safeHandle.MatchString(created.Terminal.Handle) {
		return Terminal{}, &ViewError{Step: "create terminal", Err: fmt.Errorf("unexpected handle %q", created.Terminal.Handle)}
	}
	return Terminal{handle: created.Terminal.Handle}, nil
}

func (v *Viewer) Close(ctx context.Context, terminal Terminal) error {
	_, err := v.call(ctx, "close terminal", "terminal", "close", "--terminal", terminal.handle)
	return err
}

// A clone registered with its non-Orca worktrees shown makes every mission worktree an Orca workspace.
func (v *Viewer) repo(ctx context.Context, clone string) (string, error) {
	shown, showErr := v.call(ctx, "find repo", "repo", "show", "--repo", "path:"+clone)
	if showErr == nil {
		return checkedRepoID(shown)
	}
	added, err := v.call(ctx, "add repo", "repo", "add", "--path", clone)
	if err != nil {
		return "", errors.Join(showErr, err)
	}
	repoID, err := checkedRepoID(added)
	if err != nil {
		return "", err
	}
	if _, err := v.call(ctx, "show worktrees", "repo", "set", "--repo", "id:"+repoID, "--external-worktree-visibility", "show"); err != nil {
		return "", err
	}
	return repoID, nil
}

func checkedRepoID(result replyResult) (string, error) {
	if !safeRepoID.MatchString(result.Repo.ID) {
		return "", &ViewError{Step: "read repo", Err: fmt.Errorf("unexpected repo id %q", result.Repo.ID)}
	}
	return result.Repo.ID, nil
}

func (v *Viewer) call(ctx context.Context, step string, args ...string) (replyResult, error) {
	output, err := proc.Output(ctx, proc.Request{Binary: v.cli, Args: append(args, "--json"), Env: v.env, Limit: outputLimit})
	if err != nil {
		return replyResult{}, &ViewError{Step: step, Err: err}
	}
	var parsed reply
	if err := json.Unmarshal(output, &parsed); err != nil {
		return replyResult{}, &ViewError{Step: step, Err: err}
	}
	if !parsed.OK {
		return replyResult{}, &ViewError{Step: step, Err: errors.New("orca refused")}
	}
	return parsed.Result, nil
}
