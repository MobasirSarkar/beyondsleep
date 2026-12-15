package orca

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/account"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
)

func (LinkPR) isPRLink() {}
func (KeepPR) isPRLink() {}

func (WatchLog) isTabCommand()  {}
func (RunPlayer) isTabCommand() {}

func (NeedsOwner) isAttention()  {}
func (NoAttention) isAttention() {}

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
	command := append([]string{v.beyond}, commandWords(request.Command)...)
	// Orca types --command into a login shell, so every word must need no quoting.
	for _, word := range append([]string{request.Clone, request.Worktree}, command...) {
		if !safeWord.MatchString(word) {
			return Terminal{}, &ViewError{Step: "check paths", Err: fmt.Errorf("unsafe word %q", word)}
		}
	}
	repoID, err := v.repo(ctx, request.Clone)
	if err != nil {
		return Terminal{}, err
	}
	if err := v.waitListed(ctx, repoID, request.Worktree); err != nil {
		return Terminal{}, err
	}
	created, err := v.call(ctx, "create terminal", "terminal", "create",
		"--worktree", "id:"+repoID+"::"+request.Worktree,
		"--title", request.Title,
		"--command", strings.Join(command, " "))
	if err != nil {
		return Terminal{}, err
	}
	if !safeHandle.MatchString(created.Terminal.Handle) {
		return Terminal{}, &ViewError{Step: "create terminal", Err: fmt.Errorf("unexpected handle %q", created.Terminal.Handle)}
	}
	return Terminal{handle: created.Terminal.Handle}, nil
}

// Send types text into the tab's running agent as one prompt and submits it.
func (v *Viewer) Send(ctx context.Context, terminal Terminal, text string) error {
	_, err := v.call(ctx, "send prompt", "terminal", "send", "--terminal", terminal.handle, "--text="+text, "--enter", "--wait-submit", submitWaitSeconds)
	return err
}

func (v *Viewer) Close(ctx context.Context, terminal Terminal) error {
	_, err := v.call(ctx, "close terminal", "terminal", "close", "--terminal", terminal.handle)
	return err
}

// Describe sets the worktree's row in Orca's sidebar. Values go after "=", so
// a note that starts with "-" is never read as a flag.
func (v *Viewer) Describe(ctx context.Context, request RowRequest) error {
	repoID, err := v.repo(ctx, request.Clone)
	if err != nil {
		return err
	}
	args := []string{"worktree", "set",
		"--worktree", "id:" + repoID + "::" + request.Worktree,
		"--display-name=" + request.Name,
		"--comment=" + request.Note,
		"--workspace-status=" + request.Status.id,
	}
	switch link := request.PR.(type) {
	case LinkPR:
		args = append(args, "--pr="+link.PR.String())
	case KeepPR:
	}
	switch request.Attention.(type) {
	case NeedsOwner:
		args = append(args, "--unread")
	case NoAttention:
	}
	_, err = v.call(ctx, "set row", args...)
	return err
}

func commandWords(command TabCommand) []string {
	switch c := command.(type) {
	case WatchLog:
		return []string{"watch", c.Path}
	case RunPlayer:
		return []string{"player", "--socket", c.Socket, c.Token}
	}
	return []string{"watch"}
}

func (s Status) String() string {
	return s.id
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

// A worktree made by git, not Orca, gets selector_not_found until Orca lists it.
func (v *Viewer) waitListed(ctx context.Context, repoID, worktree string) error {
	deadline := time.Now().Add(listWait)
	for {
		listed, err := v.call(ctx, "list worktrees", "worktree", "list", "--repo", "id:"+repoID)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(listed.Worktrees, func(row replyWorktree) bool { return filepath.Clean(row.Path) == filepath.Clean(worktree) }) {
			return nil
		}
		if !time.Now().Before(deadline) {
			return &ViewError{Step: "wait for worktree", Err: ErrWorktreeNotListed}
		}
		select {
		case <-ctx.Done():
			return &ViewError{Step: "wait for worktree", Err: ctx.Err()}
		case <-time.After(listEvery):
		}
	}
}

func checkedRepoID(result replyResult) (string, error) {
	if !safeRepoID.MatchString(result.Repo.ID) {
		return "", &ViewError{Step: "read repo", Err: fmt.Errorf("unexpected repo id %q", result.Repo.ID)}
	}
	return result.Repo.ID, nil
}

// ClaudeAccounts lists the Claude logins Orca manages on this host, the one
// selected in Orca first, then the rest, then the provider's own sign-in.
// An account Orca reports in a shape Beyond does not accept is left out.
func (v *Viewer) ClaudeAccounts(ctx context.Context) (account.List, error) {
	result, err := v.call(ctx, "list accounts", "account", "list", "--agent", "claude")
	if err != nil {
		return nil, err
	}
	var selected, others account.List
	for _, raw := range result.Accounts {
		parsed, err := parseAccount(raw.ID, raw.Home)
		if err != nil {
			continue
		}
		if raw.ID == result.ActiveAccountID {
			selected = append(selected, parsed)
		} else {
			others = append(others, parsed)
		}
	}
	if system, err := parseAccount(account.SystemID().String(), result.SystemDefaultHome); err == nil {
		if result.ActiveAccountID == "" || result.ActiveAccountID == account.SystemID().String() {
			selected = append(account.List{system}, selected...)
		} else {
			others = append(others, system)
		}
	}
	return append(selected, others...), nil
}

func parseAccount(rawID, rawHome string) (account.Account, error) {
	parsed, err := account.ParseID(rawID)
	if err != nil {
		return account.Account{}, err
	}
	home, err := account.ParseHome(rawHome)
	if err != nil {
		return account.Account{}, err
	}
	return account.Account{ID: parsed, Home: home}, nil
}

func (v *Viewer) call(ctx context.Context, step string, args ...string) (replyResult, error) {
	output, err := proc.Output(ctx, proc.Request{Binary: v.cli, Args: append(args, "--json"), Env: v.env, Limit: outputLimit})
	if failed, isExit := errors.AsType[*proc.ExitError](err); isExit {
		if refused, hasReply := refusal(failed.Stdout); hasReply {
			return replyResult{}, &ViewError{Step: step, Err: refused}
		}
	}
	if err != nil {
		return replyResult{}, &ViewError{Step: step, Err: err}
	}
	var parsed reply
	if err := json.Unmarshal(output, &parsed); err != nil {
		return replyResult{}, &ViewError{Step: step, Err: err}
	}
	if !parsed.OK {
		return replyResult{}, &ViewError{Step: step, Err: refusedError(parsed.Error)}
	}
	return parsed.Result, nil
}

// Orca exits non-zero and puts its error in the JSON on stdout.
func refusal(stdout []byte) (error, bool) {
	var parsed reply
	if err := json.Unmarshal(stdout, &parsed); err != nil || parsed.OK {
		return nil, false
	}
	return refusedError(parsed.Error), true
}

func refusedError(detail replyError) error {
	if detail.Code == "" {
		return errors.New("orca refused")
	}
	return fmt.Errorf("orca refused: %s: %s", detail.Code, detail.Message)
}
