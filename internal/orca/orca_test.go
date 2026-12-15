package orca_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/orca"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

var request = orca.OpenRequest{
	Clone:    "/state/beyond/repos/phoenix",
	Worktree: "/state/beyond/worktrees/digest",
	Title:    "Mission: digest",
	Command:  orca.WatchLog{Path: "/state/beyond/runs/0190.jsonl"},
}

func viewer(t *testing.T, mode string) (*orca.Viewer, string) {
	t.Helper()
	return viewerListing(t, mode, "1")
}

func viewerListing(t *testing.T, mode, after string) (*orca.Viewer, string) {
	t.Helper()
	record := filepath.Join(t.TempDir(), "calls")
	env := []string{"FAKEORCA_MODE=" + mode, "FAKEORCA_RECORD=" + record, "FAKEORCA_WORKTREE=" + request.Worktree, "FAKEORCA_LIST_AFTER=" + after}
	return orca.NewViewer(fakeOrca, "/usr/local/bin/beyond", env), record
}

func calls(t *testing.T, record string) []string {
	t.Helper()
	raw, err := os.ReadFile(record)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

func TestOpenUsesARegisteredRepoAndCloseEndsTheTab(t *testing.T) {
	v, record := viewer(t, "registered")
	terminal, err := v.Open(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Close(t.Context(), terminal); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"repo show --repo path:/state/beyond/repos/phoenix --json",
		"worktree list --repo id:repo-1 --json",
		"terminal create --worktree id:repo-1::/state/beyond/worktrees/digest --title Mission: digest --command /usr/local/bin/beyond watch /state/beyond/runs/0190.jsonl --json",
		"terminal close --terminal term_abc-1 --json",
	}
	if got := calls(t, record); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestOpenRegistersANewCloneWithItsWorktreesShown(t *testing.T) {
	v, record := viewer(t, "new")
	if _, err := v.Open(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	got := calls(t, record)
	if len(got) != 5 || got[1] != "repo add --path /state/beyond/repos/phoenix --json" ||
		got[2] != "repo set --repo id:repo-2 --external-worktree-visibility show --json" ||
		got[3] != "worktree list --repo id:repo-2 --json" ||
		!strings.HasPrefix(got[4], "terminal create --worktree id:repo-2::") {
		t.Errorf("calls: %q", got)
	}
}

func TestOpenRefuses(t *testing.T) {
	cases := map[string]struct {
		mode    string
		request orca.OpenRequest
	}{
		"shell word in log": {"registered", withLog("/state/runs/x.jsonl; rm -rf ~")},
		"space in log":      {"registered", withLog("/state/my runs/x.jsonl")},
		"odd handle":        {"bad-handle", request},
		"orca refuses":      {"refuse", request},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			v, _ := viewer(t, c.mode)
			if _, err := v.Open(t.Context(), c.request); !isViewError(err) {
				t.Fatalf("got %v, want *orca.ViewError", err)
			}
		})
	}
}

func TestAPlayerTabRunsBeyondPlayerAndTakesPrompts(t *testing.T) {
	v, record := viewer(t, "registered")
	player := request
	player.Command = orca.RunPlayer{Socket: "/state/beyond/beyond.sock", Token: "ABC234"}
	terminal, err := v.Open(t.Context(), player)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Send(t.Context(), terminal, "--- FAIL: TestDigest\nfix it"); err != nil {
		t.Fatal(err)
	}
	got := calls(t, record)
	if len(got) != 5 || !strings.HasSuffix(got[2], "--command /usr/local/bin/beyond player --socket /state/beyond/beyond.sock ABC234 --json") {
		t.Fatalf("calls: %q", got)
	}
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "terminal send --terminal term_abc-1 --text=--- FAIL: TestDigest\nfix it --enter --wait-submit 10 --json") {
		t.Errorf("a prompt that starts with a dash must stay one value: %s", raw)
	}
}

func TestAPlayerTokenThatNeedsQuotingNeverReachesOrca(t *testing.T) {
	v, record := viewer(t, "registered")
	player := request
	player.Command = orca.RunPlayer{Socket: "/state/beyond/beyond.sock", Token: "x; reboot"}
	if _, err := v.Open(t.Context(), player); !isViewError(err) {
		t.Fatalf("got %v, want *orca.ViewError", err)
	}
	if got := calls(t, record); len(got) != 1 || got[0] != "" {
		t.Errorf("orca was called: %q", got)
	}
}

func TestASendRefusalIsAViewError(t *testing.T) {
	v, _ := viewer(t, "registered")
	terminal, err := v.Open(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	gone, _ := viewer(t, "refuse")
	if err := gone.Send(t.Context(), terminal, "continue"); !isViewError(err) {
		t.Fatalf("got %v, want *orca.ViewError", err)
	}
}

func TestUnsafePathsNeverReachOrca(t *testing.T) {
	v, record := viewer(t, "registered")
	_, _ = v.Open(t.Context(), withLog("$(reboot)"))
	if got := calls(t, record); len(got) != 1 || got[0] != "" {
		t.Errorf("orca was called: %q", got)
	}
}

func withLog(log string) orca.OpenRequest {
	changed := request
	changed.Command = orca.WatchLog{Path: log}
	return changed
}

func isViewError(err error) bool {
	_, typed := errors.AsType[*orca.ViewError](err)
	return typed
}

func TestARefusalCarriesOrcasErrorCode(t *testing.T) {
	v, _ := viewer(t, "busy")
	_, err := v.Open(t.Context(), request)
	if !isViewError(err) || !strings.Contains(err.Error(), "runtime_unavailable: Orca is restarting") {
		t.Fatalf("got %v, want Orca's code and message", err)
	}
}

func TestOpenWaitsUntilOrcaListsTheWorktree(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v, record := viewerListing(t, "registered", "3")
		began := time.Now()
		if _, err := v.Open(t.Context(), request); err != nil {
			t.Fatal(err)
		}
		got := calls(t, record)
		if lists := count(got, "worktree list"); lists != 3 || !strings.HasPrefix(got[len(got)-1], "terminal create") {
			t.Errorf("calls: %q; want three lists, then the tab", got)
		}
		if waited := time.Since(began); waited != 4*time.Second {
			t.Errorf("waited %v, want two 2 s polls", waited)
		}
	})
}

func TestOpenGivesUpWhenOrcaNeverListsTheWorktree(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v, record := viewerListing(t, "registered", "never")
		began := time.Now()
		_, err := v.Open(t.Context(), request)
		if !errors.Is(err, orca.ErrWorktreeNotListed) || !isViewError(err) {
			t.Fatalf("got %v, want ErrWorktreeNotListed", err)
		}
		got := calls(t, record)
		if count(got, "terminal create") != 0 || time.Since(began) != time.Minute {
			t.Errorf("calls %q after %v; want no tab after a minute", got, time.Since(began))
		}
	})
}

func TestDescribeSetsTheRow(t *testing.T) {
	pr, err := repo.ParsePRNumber(41)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		row  orca.RowRequest
		want string
	}{
		"needs the owner": {
			orca.RowRequest{Name: "Mission: digest", Note: "Won · PR green", Status: orca.InReview, PR: orca.LinkPR{PR: pr}, Attention: orca.NeedsOwner{}},
			"worktree set --worktree id:repo-1::/state/beyond/worktrees/digest --display-name=Mission: digest --comment=Won · PR green --workspace-status=in-review --pr=41 --unread --json",
		},
		"keeps the PR and the mark": {
			orca.RowRequest{Name: "Mission: digest", Note: "-x", Status: orca.InProgress, PR: orca.KeepPR{}, Attention: orca.NoAttention{}},
			"worktree set --worktree id:repo-1::/state/beyond/worktrees/digest --display-name=Mission: digest --comment=-x --workspace-status=in-progress --json",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			v, record := viewer(t, "registered")
			c.row.Clone, c.row.Worktree = request.Clone, request.Worktree
			if err := v.Describe(t.Context(), c.row); err != nil {
				t.Fatal(err)
			}
			if got := calls(t, record); len(got) != 2 || got[1] != c.want {
				t.Errorf("calls:\n%s\nwant the second:\n%s", strings.Join(got, "\n"), c.want)
			}
		})
	}
}

func TestDescribeReportsARefusal(t *testing.T) {
	v, _ := viewer(t, "refuse")
	row := orca.RowRequest{Clone: request.Clone, Worktree: request.Worktree, Status: orca.Todo, PR: orca.KeepPR{}, Attention: orca.NoAttention{}}
	if err := v.Describe(t.Context(), row); !isViewError(err) || !strings.Contains(err.Error(), "selector_not_found") {
		t.Fatalf("got %v, want Orca's refusal", err)
	}
}

func count(lines []string, prefix string) int {
	found := 0
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			found++
		}
	}
	return found
}

func TestClaudeAccountsPutTheSelectedOneFirst(t *testing.T) {
	cases := map[string][]string{
		"managed-selected": {"41e5dad1-af99-4f5e-b97a-4a8d77e70307 /home/u/.config/orca/claude-profiles/41e5dad1/home", "0b3e6c1a-2f4d-4a7b-9c8e-1d2f3a4b5c6d /home/u/.config/orca/claude-profiles/0b3e6c1a/home", "system /home/u/.claude"},
		"system-selected":  {"system /home/u/.claude", "0b3e6c1a-2f4d-4a7b-9c8e-1d2f3a4b5c6d /home/u/.config/orca/claude-profiles/0b3e6c1a/home", "41e5dad1-af99-4f5e-b97a-4a8d77e70307 /home/u/.config/orca/claude-profiles/41e5dad1/home"},
	}
	for mode, want := range cases {
		v, _ := viewer(t, mode)
		list, err := v.ClaudeAccounts(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(list))
		for _, each := range list {
			got = append(got, each.ID.String()+" "+each.Home.String())
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s:\n%s\nwant:\n%s", mode, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}
