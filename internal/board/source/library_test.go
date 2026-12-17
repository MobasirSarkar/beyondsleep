package source_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
)

func TestLibraryReadsPinnedFilesOnce(t *testing.T) {
	workspace := tree(t, map[string]string{
		"research/2026-11-30-realtime/README.md":   "# Realtime quality\n\n## Findings\n```\n## not a heading\n```\n### Join time\n",
		"research/2026-11-30-realtime/report.html": "<html><head><title>Realtime &amp; video</title></head><body><h2>Numbers <em>now</em></h2></body></html>",
		"research/2026-11-30-realtime/data.csv":    "a,b\n",
		"research/notes.md":                        "no heading\n",
		"pins.yaml":                                "pins:\n  - research/2026-11-30-realtime/\n  - research/2026-11-30-realtime/README.md\n  - research/notes.md\n  - research/missing.md\n  - research/2026-11-30-realtime/data.csv\n",
	})
	pins, err := source.ReadPins(filepath.Join(workspace, "pins.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	library, err := source.ReadLibrary(workspace, pins)
	if err != nil {
		t.Fatal(err)
	}
	titles := map[string]source.Doc{}
	for _, doc := range library.Rows {
		titles[doc.Path] = doc
	}
	if len(library.Rows) != 3 || len(library.Unreadable) != 2 {
		t.Fatalf("got %d docs %v, unreadable %v", len(library.Rows), titles, library.Unreadable)
	}
	readme := titles["research/2026-11-30-realtime/README.md"]
	if readme.Title != "Realtime quality" || !slices.Equal(readme.Headings, []string{"Findings", "Join time"}) || readme.Pin != "research/2026-11-30-realtime" {
		t.Errorf("markdown doc: %+v", readme)
	}
	if _, isKnown := readme.Date.(source.KnownDate); !isKnown {
		t.Errorf("date from the folder name: %#v", readme.Date)
	}
	page := titles["research/2026-11-30-realtime/report.html"]
	if page.Title != "Realtime & video" || !slices.Equal(page.Headings, []string{"Numbers now"}) {
		t.Errorf("html doc: %+v", page)
	}
	if titles["research/notes.md"].Title != "notes" {
		t.Errorf("fallback title: %+v", titles["research/notes.md"])
	}
}

func TestPinsMustStayInsideTheWorkspace(t *testing.T) {
	for _, pin := range []string{"/etc/passwd", "../outside", "a/../../b", "", "a\\b", "a\x07b"} {
		dir := tree(t, map[string]string{"pins.yaml": "pins:\n  - '" + pin + "'\n"})
		if _, err := source.ReadPins(filepath.Join(dir, "pins.yaml")); err == nil {
			t.Errorf("%q must be refused", pin)
		}
	}
	pins, err := source.ReadPins(filepath.Join(t.TempDir(), "none.yaml"))
	if err != nil || len(pins.Paths()) != 0 {
		t.Fatalf("missing pins file: %v, %v", pins.Paths(), err)
	}
}

func TestResearchIsReadWithoutAPin(t *testing.T) {
	workspace := tree(t, map[string]string{
		"research/new-topic/README.md": "# New topic\n",
		"other/notes.md":               "# Not research\n",
		"pins.yaml":                    "pins: []\n",
	})
	pins, err := source.ReadPins(filepath.Join(workspace, "pins.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	library, err := source.ReadLibrary(workspace, pins)
	if err != nil || len(library.Rows) != 1 || len(library.Unreadable) != 0 {
		t.Fatalf("%v %+v", err, library)
	}
	if doc := library.Rows[0]; doc.Path != "research/new-topic/README.md" || !doc.Always {
		t.Errorf("research doc: %+v", doc)
	}
	bare := tree(t, map[string]string{"pins.yaml": "pins: []\n"})
	if library, err := source.ReadLibrary(bare, pins); err != nil || len(library.Rows) != 0 || len(library.Unreadable) != 0 {
		t.Errorf("no research folder is not a problem: %v %+v", err, library)
	}
}
