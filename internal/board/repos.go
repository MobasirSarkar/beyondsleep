package board

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Repo struct {
	Name    string
	Branch  string
	Changed int
	Track   Tracking
}

//sumtype:decl
type Tracking interface{ isTracking() }

type Tracked struct {
	Upstream string
	Ahead    int
	Behind   int
	Unpushed []Commit
}

type NoUpstream struct{}

type RepoError struct{ Problem string }

func (Tracked) isTracking()    {}
func (NoUpstream) isTracking() {}
func (RepoError) isTracking()  {}

type Commit struct {
	Hash    string
	Subject string
	At      time.Time
}

const (
	gitTimeout   = 5 * time.Second
	shownCommits = 20
)

func ReadRepos(ctx context.Context, workspace string) ([]Repo, error) {
	entries, err := os.ReadDir(workspace)
	if err != nil {
		return nil, err
	}
	var repos []Repo
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(workspace, entry.Name())
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
			continue
		}
		repos = append(repos, readRepo(ctx, entry.Name(), dir))
	}
	slices.SortFunc(repos, func(a, b Repo) int { return strings.Compare(a.Name, b.Name) })
	return repos, nil
}

func readRepo(ctx context.Context, name, dir string) Repo {
	repo := Repo{Name: name}
	out, err := git(ctx, dir, "status", "--porcelain=v2", "--branch")
	if err != nil {
		repo.Track = RepoError{Problem: err.Error()}
		return repo
	}
	tracked := Tracked{}
	hasUpstream := false
	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		line := scanner.Text()
		header, isHeader := strings.CutPrefix(line, "# ")
		if !isHeader {
			if line != "" {
				repo.Changed++
			}
			continue
		}
		key, value, _ := strings.Cut(header, " ")
		switch key {
		case "branch.head":
			repo.Branch = value
		case "branch.upstream":
			tracked.Upstream, hasUpstream = value, true
		case "branch.ab":
			ahead, behind, _ := strings.Cut(value, " ")
			tracked.Ahead, _ = strconv.Atoi(strings.TrimPrefix(ahead, "+"))
			tracked.Behind, _ = strconv.Atoi(strings.TrimPrefix(behind, "-"))
		}
	}
	if !hasUpstream {
		repo.Track = NoUpstream{}
		return repo
	}
	if tracked.Ahead > 0 {
		log, err := git(ctx, dir, "log", "--format=%h%x00%s%x00%cI", "-n", strconv.Itoa(shownCommits), "@{upstream}..HEAD")
		if err != nil {
			repo.Track = RepoError{Problem: err.Error()}
			return repo
		}
		tracked.Unpushed = parseCommits(log)
	}
	repo.Track = tracked
	return repo
}

func parseCommits(log string) []Commit {
	var commits []Commit
	for line := range strings.Lines(log) {
		fields := strings.Split(strings.TrimRight(line, "\n"), "\x00")
		if len(fields) != 3 {
			continue
		}
		at, _ := time.Parse(time.RFC3339, fields[2])
		commits = append(commits, Commit{Hash: fields[0], Subject: fields[1], At: at})
	}
	return commits
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	command.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"}
	out, err := command.Output()
	if err != nil {
		if exit, isExit := errors.AsType[*exec.ExitError](err); isExit {
			return "", &gitError{err: err, stderr: strings.TrimSpace(string(exit.Stderr))}
		}
		return "", err
	}
	return string(out), nil
}

type gitError struct {
	err    error
	stderr string
}

func (e *gitError) Error() string {
	return "git: " + e.err.Error() + ": " + e.stderr
}

func (e *gitError) Unwrap() error {
	return e.err
}
