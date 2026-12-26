// Package doctor checks that a machine and a base repo can run missions. It
// changes nothing and starts no Claude session.
package doctor

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
	"github.com/MobasirSarkar/beyondsleep/pkg/safetext"
)

func (Passed) isResult() {}
func (Warned) isResult() {}
func (Broken) isResult() {}

func Run(ctx context.Context, request Request) []Check {
	checks := []Check{
		{"sandbox", request.sandbox()},
		{"git", request.gitIdentity(ctx)},
		{"claude", request.claudeLogin(ctx)},
	}
	login := request.githubLogin(ctx)
	checks = append(checks, Check{"github", login})
	settings, err := request.Load()
	if err != nil {
		return append(checks, Check{configFile, Broken{Problem: err.Error(), Fix: "run this inside your base repo, and correct the field it names; docs/config.md lists them"}})
	}
	checks = append(checks,
		Check{configFile, Passed{Note: fmt.Sprintf("%d repo(s), %d player(s) at once", len(settings.Repos), settings.Players.Count())}},
		Check{"packs", request.packs(settings)},
		Check{"base repo", request.baseRepo(ctx)})
	if _, signedIn := login.(Passed); !signedIn {
		return checks
	}
	for _, entry := range settings.Repos.Sorted() {
		checks = append(checks, request.repo(ctx, entry)...)
	}
	return checks
}

// Print writes one line for each check, and what to do under each that did
// not pass. It returns how many are broken.
func Print(out io.Writer, checks []Check) (int, error) {
	var text strings.Builder
	broken := 0
	for _, check := range checks {
		switch result := check.Result.(type) {
		case Passed:
			fmt.Fprintf(&text, "ok    %s: %s\n", check.Name, clean(result.Note))
		case Warned:
			fmt.Fprintf(&text, "warn  %s: %s\n      advice: %s\n", check.Name, clean(result.Problem), result.Advice)
		case Broken:
			broken++
			fmt.Fprintf(&text, "fix   %s: %s\n      do: %s\n", check.Name, clean(result.Problem), result.Fix)
		}
	}
	_, err := io.WriteString(out, text.String())
	return broken, err
}

func clean(text string) string {
	return safetext.Clip(safetext.Printable(strings.Join(strings.Fields(text), " ")), noteBytes)
}

func (r Request) sandbox() Result {
	if r.Sandbox != nil {
		return Broken{Problem: r.Sandbox.Error(), Fix: "run beyond serve on a Linux machine that allows user namespaces"}
	}
	return Passed{Note: "players run in their own namespace"}
}

func (r Request) gitIdentity(ctx context.Context) Result {
	if _, err := exec.LookPath(r.Git); err != nil {
		return Broken{Problem: "git is not on PATH", Fix: "install git"}
	}
	for _, key := range []string{"user.name", "user.email"} {
		if value, err := r.output(ctx, r.Git, "config", "--global", "--get", key); err != nil || value == "" {
			return Broken{Problem: key + " is not set, so a player cannot commit", Fix: "git config --global " + key + " \"<value>\""}
		}
	}
	return Passed{Note: "commits carry a name and an email"}
}

func (r Request) claudeLogin(ctx context.Context) Result {
	if _, err := exec.LookPath(r.Claude); err != nil {
		return Broken{Problem: "claude is not on PATH", Fix: "install Claude Code: https://code.claude.com/docs/en/setup"}
	}
	// Claude prints its status and exits 1 when it is signed out.
	raw, err := r.output(ctx, r.Claude, "auth", "status")
	if exit, isExit := errors.AsType[*proc.ExitError](err); isExit {
		raw = string(exit.Stdout)
	}
	var view claudeView
	if json.Unmarshal([]byte(raw), &view) != nil {
		return Warned{Problem: "claude auth status gave no answer this version can read", Advice: "run claude once and check that it is signed in"}
	}
	if !view.LoggedIn {
		return Broken{Problem: "Claude Code is signed out", Fix: "claude auth login"}
	}
	return Passed{Note: "signed in"}
}

func (r Request) githubLogin(ctx context.Context) Result {
	if _, err := exec.LookPath(r.GH); err != nil {
		return Broken{Problem: "gh is not on PATH", Fix: "install the GitHub CLI: https://cli.github.com"}
	}
	if _, err := r.output(ctx, r.GH, "auth", "status", "--hostname", "github.com"); err != nil {
		return Broken{Problem: "gh is not signed in to github.com", Fix: fixLogin}
	}
	if protocol, err := r.output(ctx, r.GH, "config", "get", "git_protocol", "--host", "github.com"); err == nil && protocol == "ssh" {
		return Passed{Note: "signed in; git uses ssh"}
	}
	if helper, err := r.output(ctx, r.Git, "config", "--get-urlmatch", "credential.helper", "https://github.com"); err != nil || helper == "" {
		return Broken{Problem: "git has no login for github.com, so a player cannot push", Fix: "gh auth setup-git"}
	}
	return Passed{Note: "signed in; git can use the login"}
}

func (r Request) packs(settings config.Config) Result {
	if len(settings.Packs) == 0 {
		return Warned{Problem: "no pack is set, so nothing blocks a push to main or a merge", Advice: "add packs/starter from beyond init to packs in beyond.yaml"}
	}
	if err := r.Packs(settings); err != nil {
		return Broken{Problem: err.Error(), Fix: "correct the pack, or its path in beyond.yaml"}
	}
	for _, dir := range settings.Packs {
		scripts, err := filepath.Glob(filepath.Join(r.Base, dir.String(), "hooks", "*.py"))
		if err != nil || len(scripts) == 0 {
			continue
		}
		if _, err := exec.LookPath(r.Python); err != nil {
			return Broken{Problem: "a pack's hooks need python3, which is not on PATH", Fix: "install python3"}
		}
	}
	return Passed{Note: fmt.Sprintf("%d loaded", len(settings.Packs))}
}

func (r Request) baseRepo(ctx context.Context) Result {
	if _, err := r.output(ctx, r.Git, "-C", r.Base, "rev-parse", "--verify", "--quiet", mainRef); err != nil {
		return Broken{Problem: "there is no " + mainRef + ", and missions start only from there", Fix: "commit, create a private GitHub repo and push main: gh repo create <name> --private --source . --push"}
	}
	changed, err := r.output(ctx, r.Git, "-C", r.Base, "diff", "--name-only", mainRef, "--", ".")
	if err != nil {
		return Broken{Problem: err.Error(), Fix: "repair the git repo"}
	}
	if changed != "" {
		return Warned{Problem: "files here differ from " + mainRef + ": " + changed, Advice: "commit and push, or pull, so the engine and GitHub agree"}
	}
	return Passed{Note: "matches " + mainRef + " as last fetched"}
}

func (r Request) repo(ctx context.Context, entry config.Repo) []Check {
	name, path := "repo "+entry.Name.String(), "repos/"+entry.FullName.String()
	var view repoView
	if err := r.api(ctx, path, &view); err != nil {
		return []Check{{name, Broken{Problem: "cannot read " + entry.FullName.String() + ": " + err.Error(), Fix: "check the name in beyond.yaml, and that this GitHub login can see the repo"}}}
	}
	if !view.Permissions.Push {
		return []Check{{name, Broken{Problem: "this GitHub login cannot push to " + entry.FullName.String(), Fix: "give it write access, or sign in with another account: " + fixLogin}}}
	}
	base := view.DefaultBranch
	if named, isNamed := entry.Base.(repo.NamedBranch); isNamed {
		base = named.Branch.String()
	}
	var branch branchView
	if err := r.api(ctx, path+"/branches/"+base, &branch); err != nil {
		return []Check{{name, Broken{Problem: "cannot read its base branch " + base + ": " + err.Error(), Fix: "correct base for this repo in beyond.yaml"}}}
	}
	checks := []Check{{name, Passed{Note: "can push; missions start from " + base}}}
	var workflows workflowsView
	if err := r.api(ctx, path+"/actions/workflows", &workflows); err != nil || workflows.Total == 0 {
		checks = append(checks, Check{name, Warned{Problem: "no GitHub Actions workflow found; a mission is won only by a green check on its pull request", Advice: "add a workflow that runs the tests on pull_request, unless another CI reports checks"}})
	}
	if !branch.Protected {
		checks = append(checks, Check{name, Warned{Problem: base + " is not protected on GitHub", Advice: "require a pull request for " + base + " in the repo's settings; the guard stops mistakes, GitHub stops everything"}})
	}
	return checks
}

func (r Request) api(ctx context.Context, path string, view any) error {
	raw, err := r.output(ctx, r.GH, "api", path)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), view)
}

func (r Request) output(ctx context.Context, binary string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	raw, err := proc.Output(ctx, proc.Request{Binary: binary, Args: args, Env: r.Env})
	return strings.TrimSpace(string(raw)), err
}
