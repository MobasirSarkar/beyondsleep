package serve

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/internal/sqlite"
)

type fakeBranches struct {
	heads []github.BranchHead
	err   error
	calls int
}

func (f *fakeBranches) BranchHeads(context.Context, []github.BranchRequest) ([]github.BranchHead, error) {
	f.calls++
	return f.heads, f.err
}

type stuckBranches struct{ asked []time.Time }

func (f *stuckBranches) BranchHeads(ctx context.Context, _ []github.BranchRequest) ([]github.BranchHead, error) {
	f.asked = append(f.asked, time.Now())
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestBranchMovesAreRecordedOnceEvenAcrossARestart(t *testing.T) {
	h := newHarness(t, 1)
	branches := &fakeBranches{}
	h.server.deps.Branches = branches
	follower := h.server.newFollower()
	pr, _ := repo.ParsePRNumber(12)
	for _, head := range []github.BranchHead{
		pushedHead(t, "a"), pushedHead(t, "a"), pushedHead(t, "b"),
		github.HeadMerged{Repo: apiRepo(t), Branch: mainBranch(t), Commit: sha("c"), PR: pr},
	} {
		branches.heads = []github.BranchHead{head}
		h.server.checkBranches(t.Context(), follower)
	}
	h.server.checkBranches(t.Context(), h.server.newFollower())
	if got, want := h.kinds(t), []string{"found", "push", "merge"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAMoveWhileServeWasDownIsRecordedOnStart(t *testing.T) {
	h := newHarness(t, 1)
	h.server.deps.Branches = &fakeBranches{heads: []github.BranchHead{pushedHead(t, "a")}}
	h.server.checkBranches(t.Context(), h.server.newFollower())
	h.server.deps.Branches = &fakeBranches{heads: []github.BranchHead{pushedHead(t, "b")}}
	h.server.checkBranches(t.Context(), h.server.newFollower())
	if got, want := h.kinds(t), []string{"found", "push"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestOneUnreadableRepoIsLoggedOnceAndTheOthersCount(t *testing.T) {
	h := newHarness(t, 1)
	fullName, _ := repo.ParseFullName("o/gone")
	branches := &fakeBranches{heads: []github.BranchHead{github.HeadUnreadable{FullName: fullName, Reason: "no such repo"}, pushedHead(t, "a")}}
	h.server.deps.Branches = branches
	follower := h.server.newFollower()
	h.server.checkBranches(t.Context(), follower)
	h.server.checkBranches(t.Context(), follower)
	if got := h.kinds(t); !slices.Equal(got, []string{"found"}) {
		t.Fatalf("got %v", got)
	}
	branches.err = errors.New("github is down")
	h.server.checkBranches(t.Context(), follower)
	h.server.checkBranches(t.Context(), follower)
	branches.err, branches.heads = nil, []github.BranchHead{pushedHead(t, "a")}
	h.server.checkBranches(t.Context(), follower)
	logs := h.logs.String()
	for text, want := range map[string]int{"o/gone: no such repo": 1, "github is down": 1, "reading every branch from GitHub again": 1} {
		if got := strings.Count(logs, text); got != want {
			t.Errorf("%q logged %d times, want %d", text, got, want)
		}
	}
}

func TestAStuckGitHubIsGivenUpOnAndAskedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stuck := &stuckBranches{}
		server := New(Dependencies{Branches: stuck, Logger: quietLogger()})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		began := time.Now()
		go func() { done <- server.FollowBranches(ctx) }()
		time.Sleep(branchesEvery + time.Second)
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if len(stuck.asked) != 2 || stuck.asked[1].Sub(began) != branchesEvery {
			t.Fatalf("asked at %v", stuck.asked)
		}
	})
}

func TestAHookReportsAPushOnlyForARepoGitHubDoesNotHave(t *testing.T) {
	h := newHarness(t, 1)
	name, _ := repo.ParseName("engine")
	h.server.deps.Config.Follow = config.Repos{name: config.Repo{Name: name}}
	socketPath := h.serveSocket(t)
	report := func(repoName, commit string) error {
		_, err := Send(t.Context(), socketPath, Request{Kind: KindPushed, Repo: repoName, Branch: "main", Commit: commit})
		return err
	}
	for range 2 {
		if err := report("base", strings.Repeat("a", 40)); err != nil {
			t.Fatal(err)
		}
	}
	if err := report("base", strings.Repeat("b", 40)); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string][2]string{
		"a mission repo": {"api", strings.Repeat("a", 40)}, "a followed repo": {"engine", strings.Repeat("a", 40)},
		"a bad commit": {"base", "HEAD"}, "a bad name": {"../base", strings.Repeat("a", 40)},
	} {
		if _, remote := errors.AsType[*RemoteError](report(bad[0], bad[1])); !remote {
			t.Errorf("%s must be refused", name)
		}
	}
	if got, want := h.kinds(t), []string{"found", "push"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func (h *harness) kinds(t *testing.T) []string {
	t.Helper()
	size, err := sqlite.ParsePageSize(streamPage)
	if err != nil {
		t.Fatal(err)
	}
	page, err := h.store.StreamAfter(t.Context(), sqlite.FromStart{}, size)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, event := range page.Events {
		switch event.Fact.(type) {
		case sqlite.MissionMoved:
			kinds = append(kinds, "mission")
		case sqlite.BranchFound:
			kinds = append(kinds, "found")
		case sqlite.BranchPushed:
			kinds = append(kinds, "push")
		case sqlite.BranchMerged:
			kinds = append(kinds, "merge")
		}
	}
	return kinds
}

func pushedHead(t *testing.T, digit string) github.BranchHead {
	t.Helper()
	return github.HeadPushed{Repo: apiRepo(t), Branch: mainBranch(t), Commit: sha(digit)}
}

func apiRepo(t *testing.T) repo.Name {
	t.Helper()
	name, err := repo.ParseName("api")
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func mainBranch(t *testing.T) repo.Branch {
	t.Helper()
	branch, err := repo.ParseBranch("main")
	if err != nil {
		t.Fatal(err)
	}
	return branch
}
