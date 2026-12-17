package board_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/secrets"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/pkg/clock"
)

var day = time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC)

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"API-001: Digest email never sends!": "api-001-digest-email-never-sends",
		"  Ünïcode -- and   spaces ":         "n-code-and-spaces",
		"!!!":                                "",
		strings.Repeat("word ", 20):          strings.TrimSuffix(strings.Repeat("word-", 12), "-"),
		strings.Repeat("x", 70):              strings.Repeat("x", 60),
	} {
		if got := board.Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func sampleBugs() []source.Bug {
	return []source.Bug{
		{Path: "api/2026-12-04-api-014-b.md", Key: "API-014", Domain: "API"},
		{Path: "api/2026-12-01-api-001-a.md", Key: "API-001", Domain: "API"},
		{Path: "mixed/a.md", Key: "TST-004"}, {Path: "mixed/b.md", Key: "ACC-002"},
		{Path: "most/a.md", Key: "ZED-001"}, {Path: "most/b.md", Key: "ZED-002"}, {Path: "most/c.md", Key: "ABC-001"},
		{Path: "state-bugs/2026-12-02-sm-002-c.md", Key: "SM-002", Domain: "State machines"},
		{Path: "state-bugs/2026-12-03-sm-009-d.md", Key: "SM-009"},
		{Path: "web/2026-12-09-notes.md", Key: "2026-12-09-notes"},
		{Path: "loose-API-099.md", Key: "API-099"},
	}
}

func TestBugFoldersTakePrefixDomainAndNextNumber(t *testing.T) {
	want := []board.BugFolder{
		{Name: "api", Prefix: "API", Domain: "API", Next: 100}, {Name: "mixed", Prefix: "ACC", Domain: "ACC", Next: 3},
		{Name: "most", Prefix: "ZED", Domain: "ZED", Next: 3}, {Name: "state-bugs", Prefix: "SM", Domain: "State machines", Next: 10},
	}
	for range 20 {
		if got := board.BugFolders(sampleBugs()); !slices.Equal(got, want) {
			t.Fatalf("got %+v", got)
		}
	}
}

func goodBug() board.BugInput {
	return board.BugInput{Title: "Badge list loads twice", Folder: "api", Severity: "High", Repo: "api", Where: "lib/badges.ex:10", What: "Two queries run.\r\nSecond line.", Check: "Load the list and count queries."}
}

func TestNewBugWritesTheHouseFormat(t *testing.T) {
	name, body, err := board.NewBug(board.BugFolders(sampleBugs()[:4]), goodBug(), day)
	if err != nil {
		t.Fatal(err)
	}
	want := "# API-015: Badge list loads twice\n\n| Field | Value |\n|---|---|\n| Found | 2026-12-11 |\n| Domain | API |\n| Severity | High |\n| Status | Open |\n| Repo | api |\n\n## Where\nlib/badges.ex:10\n\n## What goes wrong\nTwo queries run.\nSecond line.\n\n## How to check\nLoad the list and count queries.\n"
	if name != "api/2026-12-11-api-015-badge-list-loads-twice.md" || string(body) != want {
		t.Fatalf("%s\n%s", name, body)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "api"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := board.CreateFile(dir, name, body); err != nil {
		t.Fatal(err)
	}
	read, err := source.ReadBugs(dir)
	if err != nil || len(read.Rows) != 1 || len(read.Unreadable) != 0 {
		t.Fatalf("the board must read its own bug files: %v %+v", err, read)
	}
	if bug := read.Rows[0]; bug.Key != "API-015" || bug.Repo != "api" || bug.Domain != "API" || len(read.Notes) != 0 {
		t.Fatalf("read back: %+v notes %v", bug, read.Notes)
	}
}

func TestNewBugNamesEveryProblem(t *testing.T) {
	folders := board.BugFolders(sampleBugs())
	for name, change := range map[string]func(*board.BugInput) string{
		"no title":         func(b *board.BugInput) string { b.Title = "  "; return "title" },
		"two line title":   func(b *board.BugInput) string { b.Title = "a\nb"; return "title" },
		"pipe in title":    func(b *board.BugInput) string { b.Title = "a | b"; return "title" },
		"long title":       func(b *board.BugInput) string { b.Title = strings.Repeat("a", 121); return "title" },
		"bad repo":         func(b *board.BugInput) string { b.Repo = "../etc"; return "repo" },
		"no repo":          func(b *board.BugInput) string { b.Repo = ""; return "repo" },
		"no where":         func(b *board.BugInput) string { b.Where = ""; return "where" },
		"no what":          func(b *board.BugInput) string { b.What = ""; return "what" },
		"no check":         func(b *board.BugInput) string { b.Check = ""; return "check" },
		"heading in what":  func(b *board.BugInput) string { b.What = "ok\n## Status\nFixed"; return "what" },
		"huge fix":         func(b *board.BugInput) string { b.Fix = strings.Repeat("a", 9<<10); return "fix" },
		"unknown severity": func(b *board.BugInput) string { b.Severity = "Urgent"; return "severity" },
		"folder escape":    func(b *board.BugInput) string { b.Folder = "../reports"; return "folder" },
		"unlisted folder":  func(b *board.BugInput) string { b.Folder = "web"; return "folder" },
	} {
		input := goodBug()
		key := change(&input)
		_, _, err := board.NewBug(folders, input, day)
		invalid, isInvalid := errors.AsType[*board.Invalid](err)
		if !isInvalid || invalid.Problems[key] == "" || len(invalid.Problems) != 1 {
			t.Errorf("%s: %v", name, err)
		}
	}
	input := goodBug()
	input.Fix = "Batch the two queries."
	if _, body, err := board.NewBug(folders, input, day); err != nil || !strings.HasSuffix(string(body), "\n## Fix idea\nBatch the two queries.\n") {
		t.Errorf("fix idea: %v\n%s", err, body)
	}
}

func TestCreateFileStaysInsideItsFolder(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../escape.md", "/etc/passwd-copy", "link/escape.md"} {
		if err := board.CreateFile(dir, name, []byte("x")); err == nil {
			t.Errorf("%s: written", name)
		}
	}
	entries, _ := os.ReadDir(outside)
	if len(entries) != 0 {
		t.Fatalf("a file escaped: %v", entries)
	}
	if err := board.CreateFile(dir, "a.md", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if _, isExists := errors.AsType[*board.Exists](board.CreateFile(dir, "a.md", []byte("two"))); !isExists {
		t.Error("an existing file must not be overwritten")
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "a.md")); string(raw) != "one" {
		t.Errorf("overwritten: %q", raw)
	}
	if _, isFound := errors.AsType[*secrets.Found](board.CreateFile(dir, "b.md", []byte("key AKIA"+"Z7QK3MDLPWX2N4RT"))); !isFound || board.Taken(dir, "b.md") {
		t.Error("a file holding a secret must not be written")
	}
	if board.Taken(dir, "c.md") || !board.Taken(dir, "a.md") {
		t.Error("Taken")
	}
}

func bugText() string {
	return "# API-001: Digest email never sends\n\n| Field | Value |\n|---|---|\n| Repo | api |\n\n## Where\nlib/digest/mailer.ex:42\n\n## What goes wrong\nNo mail reaches the outbox.\n# A stray heading\n\n## How to check\nRun the job.\n"
}

func zone(t *testing.T) clock.Zone {
	t.Helper()
	z, err := clock.ParseZone("UTC")
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func TestNewDraftWritesAMissionThatParses(t *testing.T) {
	bug := source.Bug{Key: "API-001", Title: "API-001: Digest email never sends", Path: "api/2026-12-01-api-001-x.md"}
	name, body, err := board.NewDraft(bug, "ms/bugs/api/2026-12-01-api-001-x.md", bugText(), board.DraftInput{Title: "Fix API-001: Digest email never sends", Repo: "api"}, day, zone(t))
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nrepo: api\n---\n# Fix API-001: Digest email never sends\n\n## Why\nBug API-001 is open: API-001: Digest email never sends\n\nNo mail reaches the outbox.\n#### A stray heading\n\n## Done when\n- the steps under How to check below no longer show the bug\n- a test covers the case and fails without the fix\n- CI is green on the pull request\n\n## Context\nFrom the bug file ms/bugs/api/2026-12-01-api-001-x.md on the base laptop.\n\n### Where\nlib/digest/mailer.ex:42\n\n### How to check\nRun the job.\n"
	if name != "api-001-digest-email-never-sends.md" || string(body) != want {
		t.Fatalf("%s\n%s", name, body)
	}
	dir := t.TempDir()
	if err := board.CreateFile(dir, name, body); err != nil {
		t.Fatal(err)
	}
	config := board.Config{Workspace: dir, Missions: board.At{Path: dir}}
	drafts, err := config.ReadDrafts(day, zone(t))
	if err != nil || len(drafts) != 1 {
		t.Fatalf("%v %+v", err, drafts)
	}
	if ready, isReady := drafts[0].Check.(board.Ready); !isReady || ready.Repo != "api" || ready.Title != "Fix API-001: Digest email never sends" {
		t.Fatalf("check: %+v", drafts[0].Check)
	}
	for _, input := range []board.DraftInput{{Title: "", Repo: "api"}, {Title: "ok", Repo: "../api"}, {Title: "ok", Repo: ""}} {
		if _, isInvalid := errors.AsType[*board.Invalid](func() error { _, _, err := board.NewDraft(bug, "x", bugText(), input, day, zone(t)); return err }()); !isInvalid {
			t.Errorf("%+v must be refused", input)
		}
	}
}

func TestReadDraftsReportsBrokenFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"good.md":     "---\nrepo: api\n---\n# Good\n\n## Why\nx\n\n## Done when\n- y\n",
		"no-repo.md":  "# Bad\n\n## Why\nx\n\n## Done when\n- y\n",
		"Bad Name.md": "---\nrepo: api\n---\n# Good\n\n## Why\nx\n\n## Done when\n- y\n",
		".hidden.md":  "x",
		"notes.txt":   "x",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(dir, name), day, day.Add(-time.Duration(len(name))*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.md"), 0o700); err != nil {
		t.Fatal(err)
	}
	drafts, err := board.Config{Missions: board.At{Path: dir}}.ReadDrafts(day, zone(t))
	if err != nil || len(drafts) != 3 {
		t.Fatalf("%v %+v", err, drafts)
	}
	if drafts[0].Name != "good.md" || drafts[1].Name != "no-repo.md" || drafts[2].Name != "Bad Name.md" {
		t.Fatalf("newest first: %s %s %s", drafts[0].Name, drafts[1].Name, drafts[2].Name)
	}
	for _, broken := range drafts[1:] {
		if problem, isBroken := broken.Check.(board.Broken); !isBroken || problem.Problem == "" {
			t.Errorf("%s: %+v", broken.Name, broken.Check)
		}
	}
	missing, err := board.Config{Missions: board.At{Path: filepath.Join(dir, "none")}}.ReadDrafts(day, zone(t))
	if err != nil || len(missing) != 0 {
		t.Errorf("a missing folder has no drafts: %v", err)
	}
	if _, isMissing := errors.AsType[*board.NotConfigured]((func() error { _, err := board.Config{Missions: board.NotSet{}}.ReadDrafts(day, zone(t)); return err })()); !isMissing {
		t.Error("an unset folder must say so")
	}
}

func TestPinsChangeOnlyInsideTheWorkspace(t *testing.T) {
	workspace := t.TempDir()
	outside := t.TempDir()
	for _, dir := range []string{"ms", "research/topic"} {
		if err := os.MkdirAll(filepath.Join(workspace, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"notes.md", "data.csv", "research/topic/a.md"} {
		if err := os.WriteFile(filepath.Join(workspace, name), []byte("# x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(workspace, "away")); err != nil {
		t.Fatal(err)
	}
	pins := filepath.Join(workspace, "ms", "board-pins.yaml")
	config := board.Config{Workspace: workspace, Pins: board.At{Path: pins}}
	for _, change := range []board.PinChange{board.Pin{Path: "research/topic/"}, board.Pin{Path: "notes.md"}} {
		if err := config.ChangePin(change); err != nil {
			t.Fatalf("%+v: %v", change, err)
		}
	}
	if raw, _ := os.ReadFile(pins); string(raw) != "pins:\n  - research/topic/\n  - notes.md\n" {
		t.Fatalf("pins file:\n%s", raw)
	}
	for _, change := range []board.PinChange{
		board.Pin{Path: "../outside"}, board.Pin{Path: "/etc"}, board.Pin{Path: "missing/"}, board.Pin{Path: "data.csv"},
		board.Pin{Path: "away"}, board.Pin{Path: "notes.md"}, board.Pin{Path: "a\\b"}, board.Unpin{Path: "never-pinned"},
	} {
		if _, isInvalid := errors.AsType[*board.Invalid](config.ChangePin(change)); !isInvalid {
			t.Errorf("%+v must be refused", change)
		}
	}
	if err := config.ChangePin(board.Unpin{Path: "research/topic"}); err != nil {
		t.Fatal(err)
	}
	read, err := source.ReadPins(pins)
	if err != nil || strings.Join(read.Paths(), ",") != "notes.md" {
		t.Fatalf("%v %v", err, read.Paths())
	}
	if err := config.ChangePin(board.Unpin{Path: "notes.md"}); err != nil {
		t.Fatal(err)
	}
	if read, err := source.ReadPins(pins); err != nil || len(read.Paths()) != 0 {
		t.Fatalf("a file with no pins must read back: %v %v", err, read.Paths())
	}
	entries, _ := os.ReadDir(filepath.Join(workspace, "ms"))
	if len(entries) != 1 {
		t.Errorf("no temp files stay behind: %v", entries)
	}
}
