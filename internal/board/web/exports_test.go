package web_test

import (
	"flag"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

var update = flag.Bool("update", false, "rewrite the golden exports and reports")

var reportIDs = regexp.MustCompile(`\b[0-9a-f]{16}\b`)

func TestExportsAndReportsMatchGoldenFiles(t *testing.T) {
	server, arena, _ := fixture(t)
	digest := arena.snapshot.Missions[0].ID
	for name, path := range map[string]string{
		"missions.csv":        "/export/missions.csv",
		"missions-won.json":   "/export/missions.json?state=won&page=2&size=10",
		"bugs-high.csv":       "/export/bugs.csv?severity=high&severity=medium",
		"library.json":        "/export/library.json",
		"reports.csv":         "/export/reports.csv",
		"night.md":            "/make/night.md",
		"night-before.md":     "/make/night.md?night=2026-12-09",
		"night.html":          "/make/night.html",
		"week.md":             "/make/week.md",
		"bugs-api.md":         "/make/bugs.md?domain=API",
		"bugs.html":           "/make/bugs.html",
		"mission-digest.md":   "/make/mission.md?id=" + digest,
		"mission-digest.html": "/make/mission.html?id=" + digest,
	} {
		response := local(t, server, path)
		if response.status != http.StatusOK || !strings.HasPrefix(response.header.Get("Content-Disposition"), "attachment;") || !strings.HasPrefix(response.header.Get("Content-Security-Policy"), "sandbox;") {
			t.Errorf("%s: %d %v", path, response.status, response.header)
			continue
		}
		got := reportIDs.ReplaceAllString(response.body, "<report-id>")
		golden := filepath.Join("testdata", "golden", name)
		if *update {
			if err := os.MkdirAll(filepath.Dir(golden), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s changed; check it, then run go test ./internal/board/web -run Golden -update\ngot:\n%s", path, got)
		}
	}
}

func TestBadExportsAreRefused(t *testing.T) {
	server, _, _ := fixture(t)
	for path, want := range map[string]int{
		"/export/missions.xml":            http.StatusNotFound,
		"/export/secrets.csv":             http.StatusBadRequest,
		"/export/bugs.csv?nope=1":         http.StatusBadRequest,
		"/make/night.pdf":                 http.StatusNotFound,
		"/make/year.md":                   http.StatusBadRequest,
		"/make/night.md?night=1999-01-01": http.StatusBadRequest,
		"/make/mission.md?id=nope":        http.StatusBadRequest,
	} {
		if response := local(t, server, path); response.status != want {
			t.Errorf("%s: got %d, want %d", path, response.status, want)
		}
	}
}

func TestSavedReportsLandInTheReportsFolder(t *testing.T) {
	server, _, _, dir := writableFixture(t)
	token := strings.Split(strings.Split(local(t, server, "/history").body, `name="token" value="`)[1], `"`)[0]
	save := func(form url.Values, header map[string]string) *httptest.ResponseRecorder {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/make/save", strings.NewReader(form.Encode()))
		request.Host = "127.0.0.1:7777"
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for key, value := range header {
			request.Header.Set(key, value)
		}
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, request)
		return recorder
	}
	week := url.Values{"token": {token}, "kind": {"week"}, "params": {""}}
	for name, header := range map[string]map[string]string{
		"cross-site fetch": {"Sec-Fetch-Site": "cross-site"},
		"other origin":     {"Origin": "http://evil.example"},
	} {
		if recorder := save(week, header); recorder.Code != http.StatusForbidden {
			t.Errorf("%s: %d", name, recorder.Code)
		}
	}
	if recorder := save(url.Values{"token": {"wrong"}, "kind": {"week"}}, nil); recorder.Code != http.StatusForbidden {
		t.Errorf("wrong token: %d", recorder.Code)
	}
	reports := filepath.Join(dir, "workspace", "ms", "reports")
	first := save(week, map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://127.0.0.1:7777"})
	second := save(week, nil)
	if first.Code != http.StatusSeeOther || second.Code != http.StatusSeeOther {
		t.Fatalf("save: %d %d", first.Code, second.Code)
	}
	for _, name := range []string{"2026-12-11-week-report.md", "2026-12-11-week-report.html", "2026-12-11-week-report-2.md", "2026-12-11-week-report-2.html"} {
		if _, err := os.Stat(filepath.Join(reports, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
	view := local(t, server, first.Header().Get("Location"))
	if view.status != http.StatusOK || !strings.Contains(view.body, "Week to 2026-12-11") || !strings.Contains(view.body, "Beyond · week") {
		t.Errorf("the saved report opens in the board: %d", view.status)
	}
	read, err := source.ReadReports(reports, nil)
	if err != nil || len(read.Unreadable) != 0 {
		t.Fatalf("read back: %v %v", err, read.Unreadable)
	}
}

func TestSecretsBlockExportsAndSaves(t *testing.T) {
	server, _, _, dir := writableFixture(t)
	bug := filepath.Join(dir, "workspace", "ms", "bugs", "api", "2026-12-01-API-001-digest-email-never-sends.md")
	raw, err := os.ReadFile(bug)
	if err != nil {
		t.Fatal(err)
	}
	leaked := strings.Replace(string(raw), "Digest email never sends", "Digest email never sends with key AKIA"+"Z7QK3MDLPWX2N4RT", 1)
	if err := os.WriteFile(bug, []byte(leaked), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/export/bugs.csv", "/export/bugs.json", "/make/bugs.md", "/make/bugs.html"} {
		response := local(t, server, path)
		if response.status != http.StatusUnprocessableEntity || !strings.Contains(response.body, "Export blocked") || strings.Contains(response.body, "Z7QK3MDLPWX2N4RT") || response.header.Get("Content-Disposition") != "" {
			t.Errorf("%s: %d", path, response.status)
		}
	}
	token := strings.Split(strings.Split(local(t, server, "/bugs").body, `name="token" value="`)[1], `"`)[0]
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/make/save", strings.NewReader(url.Values{"token": {token}, "kind": {"bugs"}}.Encode()))
	request.Host = "127.0.0.1:7777"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Errorf("save: %d", recorder.Code)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "workspace", "ms", "reports"))
	if err != nil || len(entries) != 1 {
		t.Errorf("nothing may be written: %v %d entries", err, len(entries))
	}
}

func TestNightReportsKeepToTheirWindow(t *testing.T) {
	server, arena, feed := fixture(t)
	late := arena.snapshot.Events[0]
	late.ID, late.At, late.Cause = "01a26200-0000-7fff-8fff-000000000099", "2026-12-11T01:00:00Z", status.Cause{Kind: "ci_pending"}
	arena.snapshot.Events = append(arena.snapshot.Events, late)
	_ = feed.Refresh(t.Context())
	if before := local(t, server, "/make/night.md?night=2026-12-09").body; strings.Contains(before, "2026-12-11T01:00:00Z") {
		t.Error("an event after the night ends belongs to the next night")
	}
	if tonight := local(t, server, "/make/night.md").body; !strings.Contains(tonight, "2026-12-11T01:00:00Z") || !strings.Contains(tonight, "CI is running") {
		t.Errorf("tonight's report holds tonight's events:\n%s", tonight)
	}
}

func TestOversizedFormsAreRefused(t *testing.T) {
	server, _, _ := fixture(t)
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/make/save", strings.NewReader("params="+strings.Repeat("a", 70<<10)))
	request.Host = "127.0.0.1:7777"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("a 70 KiB form: %d", recorder.Code)
	}
}
