package orca_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/orca"
)

var request = orca.OpenRequest{
	Clone:    "/state/beyond/repos/phoenix",
	Worktree: "/state/beyond/worktrees/digest",
	Title:    "Mission: digest",
	Log:      "/state/beyond/runs/0190.jsonl",
}

func viewer(t *testing.T, mode string) (*orca.Viewer, string) {
	t.Helper()
	record := filepath.Join(t.TempDir(), "calls")
	return orca.NewViewer(fakeOrca, "/usr/local/bin/beyond", []string{"FAKEORCA_MODE=" + mode, "FAKEORCA_RECORD=" + record}), record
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

func TestUnsafePathsNeverReachOrca(t *testing.T) {
	v, record := viewer(t, "registered")
	_, _ = v.Open(t.Context(), withLog("$(reboot)"))
	if got := calls(t, record); len(got) != 1 || got[0] != "" {
		t.Errorf("orca was called: %q", got)
	}
}

func withLog(log string) orca.OpenRequest {
	changed := request
	changed.Log = log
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
