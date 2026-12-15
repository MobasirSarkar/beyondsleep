package gitwork_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/gitwork"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

func TestPrepareMakesAMissionWorktreeFromTheBase(t *testing.T) {
	origin := seedOrigin(t)
	root := t.TempDir()
	git(t, "", "clone", "--quiet", origin, filepath.Join(root, "repos", "api"))
	workspace, err := gitwork.NewWorkspace("git", "gh-must-not-run", root, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	request := gitwork.WorktreeRequest{Repo: parse(t, repo.ParseName, "api"), FullName: parse(t, repo.ParseFullName, "o/api"), Base: parse(t, repo.ParseBranch, "main"), Mission: parse(t, mission.ParseSlug, "daily-digest")}

	worktree, err := workspace.Prepare(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if worktree.Branch.String() != "beyond/daily-digest" {
		t.Fatalf("branch: got %s", worktree.Branch)
	}
	if got := strings.TrimSpace(git(t, worktree.Dir, "rev-parse", "--abbrev-ref", "HEAD")); got != "beyond/daily-digest" {
		t.Fatalf("worktree HEAD: got %s", got)
	}
	if _, err := os.Stat(filepath.Join(worktree.Dir, "README.md")); err != nil {
		t.Fatalf("worktree missing base content: %v", err)
	}
	again, err := workspace.Prepare(t.Context(), request)
	if err != nil || again.Dir != worktree.Dir {
		t.Fatalf("second prepare: got %#v, %v; want the same worktree", again, err)
	}
}

func TestParallelMissionsOnOneRepoShareOneClone(t *testing.T) {
	origin := seedOrigin(t)
	root := t.TempDir()
	ghShim := filepath.Join(t.TempDir(), "gh")
	script := "#!/bin/sh\nsleep 0.2\nexec git clone --quiet " + origin + " \"$4\"\n"
	if err := os.WriteFile(ghShim, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	workspace, err := gitwork.NewWorkspace("git", ghShim, root, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	slugs := []string{"one", "two", "three", "four"}
	errs := make([]error, len(slugs))
	var group sync.WaitGroup
	for index, slug := range slugs {
		group.Go(func() {
			_, errs[index] = workspace.Prepare(t.Context(), gitwork.WorktreeRequest{
				Repo: parse(t, repo.ParseName, "api"), FullName: parse(t, repo.ParseFullName, "o/api"),
				Base: parse(t, repo.ParseBranch, "main"), Mission: parse(t, mission.ParseSlug, slug),
			})
		})
	}
	group.Wait()
	for index, err := range errs {
		if err != nil {
			t.Errorf("%s: %v", slugs[index], err)
		}
	}
}

func TestNewWorkspaceNeedsAnAbsoluteFolder(t *testing.T) {
	if _, err := gitwork.NewWorkspace("git", "gh", "relative", nil); err == nil {
		t.Fatal("want an error")
	}
}

func seedOrigin(t *testing.T) string {
	t.Helper()
	origin := filepath.Join(t.TempDir(), "origin.git")
	seed := t.TempDir()
	git(t, "", "init", "--quiet", "--bare", "--initial-branch=main", origin)
	git(t, seed, "init", "--quiet", "--initial-branch=main")
	if err := os.WriteFile(filepath.Join(seed, "README.md"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, seed, "add", "README.md")
	git(t, seed, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "-m", "seed")
	git(t, seed, "push", "--quiet", origin, "main")
	return origin
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

func parse[T any](t *testing.T, parser func(string) (T, error), raw string) T {
	t.Helper()
	value, err := parser(raw)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestRemoveDeletesTheWorktreeAndBranchAndForgivesAGoneOne(t *testing.T) {
	origin := seedOrigin(t)
	root := t.TempDir()
	git(t, "", "clone", "--quiet", origin, filepath.Join(root, "repos", "api"))
	workspace, err := gitwork.NewWorkspace("git", "gh-must-not-run", root, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	name := parse(t, repo.ParseName, "api")
	slug := parse(t, mission.ParseSlug, "daily-digest")
	worktree, err := workspace.Prepare(t.Context(), gitwork.WorktreeRequest{Repo: name, FullName: parse(t, repo.ParseFullName, "o/api"), Base: parse(t, repo.ParseBranch, "main"), Mission: slug})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree.Dir, "scratch.txt"), []byte("left behind"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := workspace.Remove(t.Context(), name, slug, gitwork.Landed{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(worktree.Dir); !os.IsNotExist(err) {
		t.Fatalf("worktree still there: %v", err)
	}
	if branches := git(t, workspace.Clone(name), "branch", "--list", "beyond/*"); strings.TrimSpace(branches) != "" {
		t.Fatalf("branch left: %q", branches)
	}
	if err := workspace.Remove(t.Context(), name, slug, gitwork.Landed{}); err != nil {
		t.Fatalf("second remove: %v", err)
	}
}

func TestDroppedWorkKeepsItsBranchAndUncommittedChanges(t *testing.T) {
	origin := seedOrigin(t)
	root := t.TempDir()
	git(t, "", "clone", "--quiet", origin, filepath.Join(root, "repos", "api"))
	workspace, err := gitwork.NewWorkspace("git", "gh-must-not-run", root, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	name := parse(t, repo.ParseName, "api")
	slug := parse(t, mission.ParseSlug, "half-done")
	worktree, err := workspace.Prepare(t.Context(), gitwork.WorktreeRequest{Repo: name, FullName: parse(t, repo.ParseFullName, "o/api"), Base: parse(t, repo.ParseBranch, "main"), Mission: slug})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree.Dir, "README.md"), []byte("edited"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := workspace.Remove(t.Context(), name, slug, gitwork.Dropped{}); err == nil {
		t.Fatal("a worktree with uncommitted changes was removed")
	}
	git(t, worktree.Dir, "checkout", "--", "README.md")
	if err := workspace.Remove(t.Context(), name, slug, gitwork.Dropped{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(worktree.Dir); !os.IsNotExist(err) {
		t.Fatalf("clean worktree still there: %v", err)
	}
	if branches := git(t, workspace.Clone(name), "branch", "--list", "beyond/*"); !strings.Contains(branches, "beyond/half-done") {
		t.Fatalf("branch gone: %q", branches)
	}
}
