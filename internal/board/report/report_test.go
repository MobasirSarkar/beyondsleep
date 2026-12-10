package report_test

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/report"
	"github.com/MobasirSarkar/beyondsleep/internal/board/secrets"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/leakcheck"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

var generated = time.Date(2026, 12, 11, 2, 30, 0, 0, time.UTC)

func sample() report.Document {
	return report.Document{
		Kind: "bugs", Slug: "digest", Title: `Bug digest: "pipes" | and <tags>`, Generated: generated, Filters: "severity=high",
		Sections: []report.Section{
			{Heading: "API", Table: report.Table{
				Columns: []report.Column{{Key: "id", Label: "ID"}, {Key: "title", Label: "Title"}},
				Rows:    [][]string{{"API-001", "a | b\nnext line"}, {"API-002", `<script>alert(1)</script>`}},
			}},
			{Heading: "Web", Table: report.Table{Columns: []report.Column{{Key: "id", Label: "ID"}}}},
		},
	}
}

func TestMarkdownIsAgentFriendly(t *testing.T) {
	file, err := report.Markdown(sample())
	if err != nil {
		t.Fatal(err)
	}
	text := string(file.Body)
	want := "---\nsource: beyond\nkind: bugs\ntitle: \"Bug digest: \\\"pipes\\\" | and <tags>\"\ngenerated: 2026-12-11T02:30:00Z\nfilters: \"severity=high\"\nrows: 2\n---\n\n# Bug digest: \"pipes\" | and <tags>\n\n## API\n\n| ID | Title |\n|---|---|\n| API-001 | a \\| b next line |\n| API-002 | <script>alert(1)</script> |\n\n## Web\n\nNo rows.\n"
	if text != want || file.Name != "2026-12-11-bugs-digest.md" {
		t.Fatalf("got %s:\n%s", file.Name, text)
	}
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, file.Name), file.Body, 0o600); err != nil {
		t.Fatal(err)
	}
	read, err := source.ReadReports(folder, nil)
	if err != nil || len(read.Rows) != 1 || len(read.Unreadable) != 0 {
		t.Fatalf("the board must read its own reports: %v %+v", err, read)
	}
	got := read.Rows[0]
	if got.Title != sample().Title || !got.Date.Equal(generated) || got.Origin != source.Origin(source.Beyond{Kind: "bugs"}) {
		t.Fatalf("read back: %+v", got)
	}
}

func TestHTMLEscapesEverything(t *testing.T) {
	file, err := report.HTML(sample())
	if err != nil {
		t.Fatal(err)
	}
	text := string(file.Body)
	if strings.Contains(text, "<script>") || !strings.Contains(text, "&lt;script&gt;alert(1)&lt;/script&gt;") || !strings.Contains(text, "<p class=\"meta\">No rows.</p>") || file.Name != "2026-12-11-bugs-digest.html" {
		t.Fatalf("html:\n%s", text)
	}
}

func TestCSVGuardsSpreadsheetFormulas(t *testing.T) {
	table := report.Table{Columns: []report.Column{{Key: "id", Label: "ID"}, {Key: "value", Label: "Value"}}, Rows: [][]string{
		{"1", "=HYPERLINK(\"http://x\")"}, {"2", "+cmd"}, {"3", "-2.5"}, {"4", "@sum"}, {"5", "plain, with comma"}, {"6", ""}, {"7", "-rf"},
	}}
	file, err := report.CSV("export", table)
	if err != nil {
		t.Fatal(err)
	}
	want := "id,value\n1,\"'=HYPERLINK(\"\"http://x\"\")\"\n2,'+cmd\n3,-2.5\n4,'@sum\n5,\"plain, with comma\"\n6,\n7,'-rf\n"
	if string(file.Body) != want || file.Name != "export.csv" {
		t.Fatalf("csv:\n%s", file.Body)
	}
}

func TestJSONKeepsColumnOrderAndStrings(t *testing.T) {
	table := report.Table{Columns: []report.Column{{Key: "zeta", Label: "Z"}, {Key: "alpha", Label: "A"}}, Rows: [][]string{{"1", "<b>"}}}
	file, err := report.JSON("export", "missions", generated, "state=won", table)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Entity    string              `json:"entity"`
		Generated string              `json:"generated"`
		Filters   string              `json:"filters"`
		Count     int                 `json:"count"`
		Rows      []map[string]string `json:"rows"`
	}
	if err := json.Unmarshal(file.Body, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Entity != "missions" || decoded.Count != 1 || decoded.Rows[0]["alpha"] != "<b>" || decoded.Filters != "state=won" || decoded.Generated != "2026-12-11T02:30:00Z" {
		t.Fatalf("decoded: %+v", decoded)
	}
	if strings.Index(string(file.Body), `"zeta"`) > strings.Index(string(file.Body), `"alpha"`) {
		t.Fatalf("columns keep their order:\n%s", file.Body)
	}
}

func TestEveryFormatRefusesSecrets(t *testing.T) {
	doc := sample()
	doc.Sections[0].Table.Rows[0][1] = "AKIA" + "Z7QK3MDLPWX2N4RT"
	_, markdownErr := report.Markdown(doc)
	_, htmlErr := report.HTML(doc)
	_, csvErr := report.CSV("x", doc.Sections[0].Table)
	_, jsonErr := report.JSON("x", "bugs", generated, "", doc.Sections[0].Table)
	for name, err := range map[string]error{"markdown": markdownErr, "html": htmlErr, "csv": csvErr, "json": jsonErr} {
		if _, found := errors.AsType[*secrets.Found](err); !found {
			t.Errorf("%s: %v", name, err)
		}
	}
}
