package source_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
)

func TestReportsAreLabelledByOriginAndVersioned(t *testing.T) {
	beyond := tree(t, map[string]string{
		"2026-12-10-night-report.md":   "---\nsource: beyond\nkind: night\ngenerated: 2026-12-10T06:00:00Z\ntitle: Night of 9 Dec\n---\n# Night\n",
		"2026-12-10-night-report.html": "<html><head><title>Night of 9 Dec</title></head><body><h2>Clears</h2></body></html>",
	})
	downloads := tree(t, map[string]string{
		"tasks-posts-CK-OLD.md": export("CK-OLD", "2026-12-09T10:00:00Z", "https://team.example.com/tasks/posts/"),
		"tasks-posts-CK-NEW.md": export("CK-NEW", "2026-12-10T12:43:00Z", "https://team.example.com/tasks/posts/"),
		"notes.md":              "# Just notes\n",
		"other.md":              "---\ntitle: a draft\n---\n# Draft\n",
		"broken.md":             "---\nexport_id: CK-BAD\nexported_at: yesterday\nsource: https://team.example.com/x/\n---\n",
	})
	result, err := source.ReadReports(beyond, []string{downloads})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != 4 || len(result.Unreadable) != 1 {
		t.Fatalf("got %d rows, unreadable %v; want 4 and the broken export", len(result.Rows), result.Unreadable)
	}
	for index := 1; index < len(result.Rows); index++ {
		if result.Rows[index].Date.After(result.Rows[index-1].Date) {
			t.Fatalf("reports must be newest first: %s after %s", result.Rows[index].Path, result.Rows[index-1].Path)
		}
	}
	var newest source.Report
	for _, report := range result.Rows {
		if report.Path == "tasks-posts-CK-NEW.md" {
			newest = report
		}
	}
	if newest.Title != "Posts tasks" || !reflect.DeepEqual(newest.Version, source.Version(source.Latest{})) {
		t.Fatalf("latest export: %+v", newest)
	}
	external, isExternal := newest.Origin.(source.External)
	if !isExternal || external.Host != "team.example.com" || external.ExportID != "CK-NEW" || external.Confidential == "" {
		t.Fatalf("external origin: %#v", newest.Origin)
	}
	var older, beyondMarkdown source.Report
	for _, report := range result.Rows {
		switch report.Path {
		case "tasks-posts-CK-OLD.md":
			older = report
		case "2026-12-10-night-report.md":
			beyondMarkdown = report
		}
	}
	if !reflect.DeepEqual(older.Version, source.Version(source.OlderExport{Newer: "CK-NEW"})) {
		t.Errorf("older export: %#v", older.Version)
	}
	if !reflect.DeepEqual(beyondMarkdown.Origin, source.Origin(source.Beyond{Kind: "night"})) || beyondMarkdown.Title != "Night of 9 Dec" {
		t.Errorf("beyond report: %+v", beyondMarkdown)
	}
}

func TestMissingReportsFolderIsEmpty(t *testing.T) {
	result, err := source.ReadReports(t.TempDir()+"/none", nil)
	if err != nil || len(result.Rows) != 0 {
		t.Fatalf("got %v, %v", result, err)
	}
}

func export(id, at, link string) string {
	return "---\nconfidential: \"Internal. Do not redistribute.\"\nexported_by: someone@example.com\nexported_at: " + at + "\nexport_id: " + id + "\nsource: " + link + "\ntitle: \"Posts tasks\"\nsidebarTitle: \"Posts\"\n---\n\n# Posts tasks\n\n## Done\n"
}

func TestRealLibraryAndReportsAreRead(t *testing.T) {
	workspace, downloads := os.Getenv("BEYOND_REAL_WORKSPACE"), os.Getenv("BEYOND_REAL_DOWNLOADS")
	if workspace == "" || downloads == "" {
		t.Skip("set BEYOND_REAL_WORKSPACE and BEYOND_REAL_DOWNLOADS to check real files")
	}
	pins, err := source.ReadPins(filepath.Join(workspace, "ms", "board-pins.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	library, err := source.ReadLibrary(workspace, pins)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("library: %d docs, unreadable %v", len(library.Rows), library.Unreadable)
	for _, doc := range library.Rows {
		if doc.Title == "" {
			t.Errorf("%s: no title", doc.Path)
		}
	}
	reports, err := source.ReadReports(filepath.Join(workspace, "ms", "reports"), []string{downloads})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("reports: %d, unreadable %v", len(reports.Rows), reports.Unreadable)
	for _, report := range reports.Rows {
		t.Logf("%s | %T | %T | %s", report.Date.Format(time.DateTime), report.Origin, report.Version, report.Title)
	}
	if len(library.Unreadable)+len(reports.Unreadable) != 0 {
		t.Error("real files must all be readable")
	}
}
