package github_test

import (
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

//go:embed testdata/branch_heads.json
var branchHeads string

func TestBranchHeadsKeepsGoodReposWhenOneIsMissing(t *testing.T) {
	requests := branchRequests(t)
	client, args := fakeGH(t, branchHeads, "gh: Could not resolve to a Repository", "1")
	heads, err := client.BranchHeads(t.Context(), requests)
	if err != nil {
		t.Fatal(err)
	}
	if len(heads) != 3 {
		t.Fatalf("got %d heads", len(heads))
	}
	main, _ := repo.ParseBranch("main")
	merged, _ := repo.ParseCommitSHA("490e961c96c1e914a92bc92c558f1ed52b19ec11")
	pr, _ := repo.ParsePRNumber(41)
	if want := (github.HeadMerged{Repo: requests[0].Repo, Branch: main, Commit: merged, PR: pr}); !reflect.DeepEqual(heads[0], github.BranchHead(want)) {
		t.Errorf("merge: got %#v", heads[0])
	}
	if pushed, isPush := heads[1].(github.HeadPushed); !isPush || pushed.Branch.String() != "trunk" {
		t.Errorf("push to the default branch: got %#v", heads[1])
	}
	if missing, isMissing := heads[2].(github.HeadUnreadable); !isMissing || missing.FullName != requests[2].FullName {
		t.Errorf("missing repo: got %#v", heads[2])
	}
	sent := readArgs(t, args)
	if !strings.HasPrefix(sent, "api\ngraphql\n-f\nquery=query(") || !strings.Contains(sent, "\n-f\nb0=refs/heads/main\n") {
		t.Errorf("gh args: %s", sent)
	}
	if query, _, _ := strings.Cut(sent, "\n-f\no0="); strings.Contains(query, "beyondsleep") {
		t.Error("repo names go in variables, never in the query text")
	}
}

func TestBranchHeadsReportsARefusedLogin(t *testing.T) {
	client, _ := fakeGH(t, `{"message":"Bad credentials","status":"401"}`, "gh: Bad credentials (HTTP 401)", "1")
	_, err := client.BranchHeads(t.Context(), branchRequests(t))
	failed, typed := errors.AsType[*github.BranchHeadsError](err)
	if !typed || failed.Error() != "github: read branch heads: gh: Bad credentials (HTTP 401)" {
		t.Fatalf("got %v", err)
	}
}

func FuzzParseBranchHeads(f *testing.F) {
	f.Add(branchHeads)
	f.Add(`{"data":{"r0":{"ref":{"name":"--force","target":{"oid":"x"}}}}}`)
	name, _ := repo.ParseName("api")
	fullName, _ := repo.ParseFullName("o/api")
	requests := []github.BranchRequest{{Repo: name, FullName: fullName, Base: repo.DefaultBranch{}}}
	f.Fuzz(func(t *testing.T, raw string) {
		heads, err := github.ParseBranchHeads([]byte(raw), requests)
		if err == nil && (len(heads) != 1 || heads[0] == nil) {
			t.Fatalf("got %#v", heads)
		}
	})
}

func branchRequests(t *testing.T) []github.BranchRequest {
	t.Helper()
	main, err := repo.ParseBranch("main")
	if err != nil {
		t.Fatal(err)
	}
	var requests []github.BranchRequest
	for _, target := range []struct {
		name, fullName string
		base           repo.BaseBranch
	}{
		{"engine", "MobasirSarkar/beyondsleep", repo.NamedBranch{Branch: main}},
		{"cli", "cli/cli", repo.DefaultBranch{}},
		{"gone", "cli/no-such-repo-x", repo.NamedBranch{Branch: main}},
	} {
		name, nameErr := repo.ParseName(target.name)
		fullName, fullNameErr := repo.ParseFullName(target.fullName)
		if err := errors.Join(nameErr, fullNameErr); err != nil {
			t.Fatal(err)
		}
		requests = append(requests, github.BranchRequest{Repo: name, FullName: fullName, Base: target.base})
	}
	return requests
}

func fakeGH(t *testing.T, stdout, stderr, exit string) (*github.Client, string) {
	t.Helper()
	dir := t.TempDir()
	answer, args, binary := filepath.Join(dir, "answer"), filepath.Join(dir, "args"), filepath.Join(dir, "gh")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + args + "\ncat " + answer + "\necho '" + stderr + "' >&2\nexit " + exit + "\n"
	if err := errors.Join(os.WriteFile(answer, []byte(stdout), 0o600), os.WriteFile(binary, []byte(script), 0o700)); err != nil {
		t.Fatal(err)
	}
	return github.NewClient(binary, []string{"PATH=/usr/bin:/bin"}), args
}

func readArgs(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
