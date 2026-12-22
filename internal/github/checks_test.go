package github_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/github"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
)

var head = strings.Repeat("a", 40)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

func checkRun(status, conclusion, url string) string {
	return fmt.Sprintf(`{"__typename":"CheckRun","name":"test","status":%q,"conclusion":%q,"detailsUrl":%q,"startedAt":"x","workflowName":"CI"}`, status, conclusion, url)
}

func statusContext(state string) string {
	return fmt.Sprintf(`{"__typename":"StatusContext","context":"ci/legacy","state":%q,"targetUrl":"https://example.com"}`, state)
}

func view(entries ...string) []byte {
	return []byte(fmt.Sprintf(`{"headRefOid":%q,"statusCheckRollup":[%s]}`, head, strings.Join(entries, ",")))
}

func TestParseChecks(t *testing.T) {
	failedURL := "https://github.com/o/r/actions/runs/48070177309/job/147490608330"
	cases := map[string]struct {
		raw  []byte
		want string
	}{
		"no checks yet":       {view(), "github.CIPending"},
		"all passed":          {view(checkRun("COMPLETED", "SUCCESS", ""), checkRun("COMPLETED", "SKIPPED", ""), statusContext("SUCCESS")), "github.CIPassed"},
		"one running":         {view(checkRun("COMPLETED", "SUCCESS", ""), checkRun("IN_PROGRESS", "", "")), "github.CIPending"},
		"status pending":      {view(statusContext("PENDING")), "github.CIPending"},
		"a failure waits":     {view(checkRun("IN_PROGRESS", "", ""), checkRun("COMPLETED", "FAILURE", failedURL)), "github.CIPending"},
		"failed, all ended":   {view(checkRun("COMPLETED", "SUCCESS", ""), checkRun("COMPLETED", "FAILURE", failedURL)), "github.CIFailed"},
		"status error is red": {view(statusContext("ERROR")), "github.CIFailed"},
		"timed out is red":    {view(checkRun("COMPLETED", "TIMED_OUT", "")), "github.CIFailed"},
		"cancelled is red":    {view(checkRun("COMPLETED", "CANCELLED", "")), "github.CIFailed"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			status, err := github.ParseChecks(tc.raw)
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%T", status); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
	failed, err := github.ParseChecks(view(checkRun("COMPLETED", "FAILURE", failedURL)))
	if err != nil {
		t.Fatal(err)
	}
	run, isRun := failed.(github.CIFailed).Checks[0].RunID.(github.ActionsRun)
	if !isRun || run.Number != "48070177309" {
		t.Fatalf("run id: got %#v", failed.(github.CIFailed).Checks[0].RunID)
	}
}

func TestParseChecksRejectsTheUnknown(t *testing.T) {
	cases := map[string][]byte{
		"unknown conclusion": view(checkRun("COMPLETED", "MAYBE", "")),
		"unknown status":     view(checkRun("PAUSED", "", "")),
		"unknown type":       view(`{"__typename":"Robot","name":"x"}`),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := github.ParseChecks(raw)
			if _, typed := errors.AsType[*github.UnknownCheckStateError](err); !typed {
				t.Fatalf("got %v, want *github.UnknownCheckStateError", err)
			}
		})
	}
	if _, err := github.ParseChecks([]byte(`{"headRefOid":"--force","statusCheckRollup":[]}`)); err == nil {
		t.Error("an unsafe head SHA: want an error")
	}
}

func TestRunIDOnlyFromGitHubActionsURLs(t *testing.T) {
	for _, url := range []string{"https://evil.example/o/r/actions/runs/1", "https://github.com/o/r/actions/runs/1;rm", "https://github.com/o/r/pull/1"} {
		status, err := github.ParseChecks(view(checkRun("COMPLETED", "FAILURE", url)))
		if err != nil {
			t.Fatal(err)
		}
		if _, none := status.(github.CIFailed).Checks[0].RunID.(github.NoActionsRun); !none {
			t.Errorf("%s: want NoActionsRun", url)
		}
	}
}

func TestParsePullRequests(t *testing.T) {
	fullName, _ := repo.ParseFullName("o/api")
	branch, _ := repo.ParseBranch("beyond/digest")
	none, err := github.ParsePullRequests([]byte(`[]`), fullName, branch)
	if _, isNone := none.(engine.NoPullRequest); err != nil || !isNone {
		t.Fatalf("empty list: got %#v, %v", none, err)
	}
	one, err := github.ParsePullRequests([]byte(fmt.Sprintf(`[{"number":7,"headRefOid":%q}]`, head)), fullName, branch)
	opened, isOpened := one.(engine.PullRequestOpened)
	if err != nil || !isOpened || opened.PR.String() != "7" {
		t.Fatalf("one: got %#v, %v", one, err)
	}
	_, err = github.ParsePullRequests([]byte(fmt.Sprintf(`[{"number":7,"headRefOid":%q},{"number":8,"headRefOid":%q}]`, head, head)), fullName, branch)
	if _, typed := errors.AsType[*github.MultiplePullRequestsError](err); !typed {
		t.Fatalf("two: got %v, want *github.MultiplePullRequestsError", err)
	}
}

func TestParseBase(t *testing.T) {
	base, err := github.ParseBase([]byte(`{"baseRefName":"beyond/first"}`))
	if err != nil || base.String() != "beyond/first" {
		t.Fatalf("got %v, %v; want beyond/first", base, err)
	}
	if _, err := github.ParseBase([]byte(`{"baseRefName":"../main"}`)); err == nil {
		t.Fatal("a base that is no branch name must be refused")
	}
}
