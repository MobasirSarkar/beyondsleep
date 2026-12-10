package source_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
)

func TestBugWithAFieldTable(t *testing.T) {
	dir := tree(t, map[string]string{
		"access/2026-11-15-acc-001-rules-survive.md": "# ACC-001: Rules survive a rollback\n\n| Field | Value |\n|---|---|\n| Found | 2026-11-15 |\n| Domain | Access |\n| Severity | High |\n| Status | Fixed (PR [#161](https://github.com/o/r/pull/161)) |\n| Repo | r |\n\n## Where\nlib/a.ex:31\n\n## Fix idea\nUse a table.\n",
		"README.md": "# Index\n",
		"notes.txt": "ignored",
	})
	result := readBugs(t, dir)
	if len(result.Rows) != 1 || len(result.Unreadable) != 0 || len(result.Notes) != 0 {
		t.Fatalf("got %d rows, %v unreadable, %v notes", len(result.Rows), result.Unreadable, result.Notes)
	}
	bug := result.Rows[0]
	want := map[string]any{
		"key": "ACC-001", "folder": "access", "domain": "Access", "repo": "r",
		"found":    source.Date(source.KnownDate{Day: time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)}),
		"severity": source.Severity(source.SeverityHigh{}), "status": source.Status(source.StatusFixed{}),
		"links":    []string{"https://github.com/o/r/pull/161"},
		"sections": []source.Section{{Heading: "Where", Body: "lib/a.ex:31"}, {Heading: "Fix idea", Body: "Use a table."}},
	}
	got := map[string]any{
		"key": bug.Key, "folder": bug.Folder, "domain": bug.Domain, "repo": bug.Repo, "found": bug.Found,
		"severity": bug.Severity, "status": bug.Status, "links": bug.PullLinks, "sections": bug.Sections,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %#v\nwant %#v", got, want)
	}
}

func TestBugWithoutATableIsReadWithNotes(t *testing.T) {
	dir := tree(t, map[string]string{
		"ms/2026-12-05-false-lost-session.md": "# Scheduler marks a live session as lost\n\nFound 2026-12-05 (plan 217). The block stayed.\n\nFix: check first.\n",
		"trust/LOCK.md":                       "no heading here\n",
	})
	result := readBugs(t, dir)
	if len(result.Rows) != 2 {
		t.Fatalf("rows: %d", len(result.Rows))
	}
	byPath := map[string]source.Bug{}
	for _, bug := range result.Rows {
		byPath[bug.Path] = bug
	}
	lost := byPath["ms/2026-12-05-false-lost-session.md"]
	if lost.Key != "2026-12-05-false-lost-session" || lost.Summary == "" || !reflect.DeepEqual(lost.Found, source.Date(source.KnownDate{Day: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)})) {
		t.Errorf("no-table bug: %+v", lost)
	}
	lock := byPath["trust/LOCK.md"]
	if lock.Title != "LOCK" || !reflect.DeepEqual(lock.Found, source.Date(source.UnknownDate{})) {
		t.Errorf("no-heading bug: %+v", lock)
	}
	fields := map[string]int{}
	for _, note := range result.Notes {
		fields[note.Field]++
	}
	if fields["status"] != 2 || fields["severity"] != 2 || fields["title"] != 1 || fields["found"] != 1 {
		t.Errorf("notes: %v", fields)
	}
}

func TestStatusWordsAreNormalised(t *testing.T) {
	cases := map[string]source.Status{
		"Open": source.StatusOpen{}, "Open: PR https://x": source.StatusOpen{}, "Fixed (047)": source.StatusFixed{},
		"Server fixed": source.StatusFixed{}, "Fixed on branch fix-1": source.StatusInProgress{}, "In progress": source.StatusInProgress{},
		"Deployed": source.StatusDeployed{}, "Not reproducible": source.StatusNotABug{}, "Parked": source.StatusUnknown{Raw: "Parked"},
	}
	for raw, want := range cases {
		dir := tree(t, map[string]string{"a.md": "# A\n\n| Field | Value |\n|---|---|\n| Status | " + raw + " |\n| Severity | Low |\n"})
		if got := readBugs(t, dir).Rows[0].Status; !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %#v, want %#v", raw, got, want)
		}
	}
}

func TestUnreadableBugFilesAreListedNotFatal(t *testing.T) {
	dir := tree(t, map[string]string{"good.md": "# Good\n", "bad.md": "# Bad \xff\n", "huge.md": "# Huge\n" + strings.Repeat("x", 300<<10)})
	if err := os.Symlink("/etc/passwd", filepath.Join(dir, "link.md")); err != nil {
		t.Fatal(err)
	}
	result := readBugs(t, dir)
	if len(result.Rows) != 1 || len(result.Unreadable) != 2 {
		t.Fatalf("got %d rows, unreadable %v", len(result.Rows), result.Unreadable)
	}
}

func TestEveryRealBugFileIsRead(t *testing.T) {
	dir := os.Getenv("BEYOND_REAL_BUGS")
	if dir == "" {
		t.Skip("set BEYOND_REAL_BUGS to a bugs folder to check real files")
	}
	result := readBugs(t, dir)
	if len(result.Unreadable) != 0 {
		t.Errorf("unreadable: %v", result.Unreadable)
	}
	statuses := map[string]int{}
	for _, bug := range result.Rows {
		if bug.Title == "" || bug.Key == "" {
			t.Errorf("%s: missing title or key", bug.Path)
		}
		statuses[typeName(bug.Status)]++
	}
	t.Logf("%d bugs, statuses %v, %d notes", len(result.Rows), statuses, len(result.Notes))
	for _, note := range result.Notes {
		t.Logf("note %s %s %q", note.Path, note.Field, note.Value)
	}
}

func readBugs(t *testing.T, dir string) source.Result[source.Bug] {
	t.Helper()
	result, err := source.ReadBugs(dir)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func typeName(value any) string {
	return reflect.TypeOf(value).Name()
}
