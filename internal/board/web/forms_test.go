package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tokenOf(t *testing.T, handler http.Handler) string {
	t.Helper()
	body := local(t, handler, "/history").body
	_, after, found := strings.Cut(body, `name="token" value="`)
	if !found {
		t.Fatal("no token on the page")
	}
	token, _, _ := strings.Cut(after, `"`)
	return token
}

func post(t *testing.T, handler http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(form.Encode()))
	request.Host = "127.0.0.1:7777"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Sec-Fetch-Site", "same-origin")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func bugForm(token string) url.Values {
	return url.Values{"token": {token}, "title": {"Badge list loads twice"}, "folder": {"api"}, "severity": {"High"}, "repo": {"api"}, "where": {"lib/badges.ex:10"}, "what": {"Two queries run."}, "check": {"Count queries."}}
}

func TestNewBugFormWritesOneFile(t *testing.T) {
	server, _, _, dir := writableFixture(t)
	token := tokenOf(t, server)
	bugs := filepath.Join(dir, "workspace", "ms", "bugs")

	forged := bugForm("wrong")
	if recorder := post(t, server, "/bugs/new", forged); recorder.Code != http.StatusForbidden {
		t.Errorf("forged token: %d", recorder.Code)
	}
	bad := bugForm(token)
	bad.Set("title", "")
	bad.Set("folder", "../reports")
	recorder := post(t, server, "/bugs/new", bad)
	body := recorder.Body.String()
	if recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(body, `aria-invalid="true"`) || !strings.Contains(body, "Pick one of the listed folders.") || !strings.Contains(body, "Two queries run.") {
		t.Errorf("invalid form: %d\n%s", recorder.Code, body)
	}

	recorder = post(t, server, "/bugs/new", bugForm(token))
	want := "/bugs/view/api/2026-12-11-api-003-badge-list-loads-twice.md"
	if recorder.Code != http.StatusSeeOther || recorder.Header().Get("Location") != want {
		t.Fatalf("save: %d %s", recorder.Code, recorder.Header().Get("Location"))
	}
	if page := local(t, server, want); page.status != http.StatusOK || !strings.Contains(page.body, "API-003: Badge list loads twice") {
		t.Errorf("the new bug opens: %d", page.status)
	}
	if again := post(t, server, "/bugs/new", bugForm(token)); again.Header().Get("Location") != "/bugs/view/api/2026-12-11-api-004-badge-list-loads-twice.md" {
		t.Errorf("the next bug takes the next id: %s", again.Header().Get("Location"))
	}
	entries, _ := os.ReadDir(filepath.Join(bugs, "api"))
	if len(entries) != 4 {
		t.Errorf("api folder: %d files", len(entries))
	}
}

func TestDraftFromBugLandsOnBase(t *testing.T) {
	server, _, _, dir := writableFixture(t)
	token := tokenOf(t, server)
	bugPage := local(t, server, "/bugs/view/api/2026-12-01-API-001-digest-email-never-sends.md").body
	for _, want := range []string{"Draft a mission from this bug", `name="bug" value="api/2026-12-01-API-001-digest-email-never-sends.md"`, `value="Fix API-001: Digest email never sends"`, "Hand to agent", "Fix bug API-001 in api. Read the bug file first: " + dir + "/workspace/ms/bugs/api/2026-12-01-API-001-digest-email-never-sends.md"} {
		if !strings.Contains(html.UnescapeString(bugPage), want) {
			t.Errorf("bug page: missing %q", want)
		}
	}
	form := url.Values{"token": {token}, "bug": {"api/2026-12-01-API-001-digest-email-never-sends.md"}, "title": {"Fix API-001: Digest email never sends"}, "repo": {"api"}}
	recorder := post(t, server, "/missions/drafts", form)
	if recorder.Code != http.StatusSeeOther || recorder.Header().Get("Location") != "/base#drafts" {
		t.Fatalf("draft: %d %s", recorder.Code, recorder.Body.String())
	}
	draft := filepath.Join(dir, "workspace", "ms", "missions", "api-001-digest-email-never-sends.md")
	raw, err := os.ReadFile(draft)
	if err != nil || !strings.HasPrefix(string(raw), "---\nrepo: api\n---\n# Fix API-001: Digest email never sends\n") || !strings.Contains(string(raw), "ms/bugs/api/2026-12-01-API-001-digest-email-never-sends.md") {
		t.Fatalf("draft file: %v\n%s", err, raw)
	}
	base := local(t, server, "/base").body
	if !strings.Contains(base, "api-001-digest-email-never-sends.md") || !strings.Contains(base, "ready to start") {
		t.Errorf("Base lists the draft")
	}
	if again := post(t, server, "/missions/drafts", form); again.Code != http.StatusConflict {
		t.Errorf("a second draft must not overwrite: %d", again.Code)
	}
	for name, change := range map[string][2]string{"escape": {"bug", "../reports/2026-12-10-night-report.md"}, "unknown bug": {"bug", "api/nope.md"}, "bad repo": {"repo", "../x"}} {
		bad := url.Values{}
		for key, value := range form {
			bad[key] = value
		}
		bad.Set(change[0], change[1])
		if recorder := post(t, server, "/missions/drafts", bad); recorder.Code != http.StatusBadRequest && recorder.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", name, recorder.Code)
		}
	}
	if entries, _ := os.ReadDir(filepath.Dir(draft)); len(entries) != 1 {
		t.Errorf("only one draft may exist: %d", len(entries))
	}
}

func TestDraftsOpenAndPage(t *testing.T) {
	server, _, _, dir := writableFixture(t)
	drafts := filepath.Join(dir, "workspace", "ms", "missions")
	if err := os.MkdirAll(drafts, 0o700); err != nil {
		t.Fatal(err)
	}
	for n := range 12 {
		text := fmt.Sprintf("---\nrepo: api\n---\n# Draft %02d\n## Why\nAsked.\n## Done when\n- it ships\n", n)
		if err := os.WriteFile(filepath.Join(drafts, fmt.Sprintf("draft-%02d.md", n)), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	first := local(t, server, "/base?size=10").body
	for _, want := range []string{`href="/base/drafts/draft-`, "Showing <b>1–10</b> of <b>12</b>", `rel="next"`} {
		if !strings.Contains(first, want) {
			t.Errorf("first page: missing %q", want)
		}
	}
	if second := local(t, server, "/base?size=10&page=2").body; !strings.Contains(second, "Showing <b>11–12</b> of <b>12</b>") {
		t.Error("second page shows the last two drafts")
	}
	view := local(t, server, "/base/drafts/draft-03.md")
	if view.status != http.StatusOK || !strings.Contains(view.body, "Draft 03") || !strings.Contains(view.body, "repo: api") || strings.Contains(view.body, "<h2>repo: api") {
		t.Errorf("draft view: %d", view.status)
	}
	if raw := local(t, server, "/base/drafts/raw/draft-03.md"); raw.status != http.StatusOK || !strings.HasPrefix(raw.body, "---\nrepo: api\n") {
		t.Errorf("raw draft: %d", raw.status)
	}
	for _, path := range []string{"/base/drafts/nope.md", "/base/drafts/..%2Fboard-pins.yaml", "/base/drafts/raw/..%2Fboard-pins.yaml"} {
		if got := local(t, server, path).status; got != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", path, got)
		}
	}
}

func TestPinsChangeFromTheLibrary(t *testing.T) {
	server, _, _, dir := writableFixture(t)
	token := tokenOf(t, server)
	pins := filepath.Join(dir, "workspace", "ms", "board-pins.yaml")
	if recorder := post(t, server, "/library/pins", url.Values{"token": {token}, "pin": {"on"}, "path": {"ms/bugs/api"}}); recorder.Code != http.StatusSeeOther {
		t.Fatalf("pin: %d", recorder.Code)
	}
	library := local(t, server, "/library").body
	if !strings.Contains(library, "API-001: Digest email never sends") || !strings.Contains(library, `aria-label="Unpin ms/bugs/api"`) {
		t.Error("the pinned folder shows in the library")
	}
	recorder := post(t, server, "/library/pins", url.Values{"token": {token}, "pin": {"on"}, "path": {"../../etc"}})
	if recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(recorder.Body.String(), "must be a path inside the workspace") || !strings.Contains(recorder.Body.String(), `value="../../etc"`) {
		t.Errorf("escape: %d", recorder.Code)
	}
	if recorder := post(t, server, "/library/pins", url.Values{"token": {token}, "pin": {"off"}, "path": {"research/realtime"}}); recorder.Code != http.StatusSeeOther {
		t.Fatalf("unpin: %d", recorder.Code)
	}
	if raw, _ := os.ReadFile(pins); string(raw) != "pins:\n  - ms/bugs/api/\n" {
		t.Errorf("pins file:\n%s", raw)
	}
	if recorder := post(t, server, "/library/pins", url.Values{"token": {token}, "pin": {"off"}, "path": {"research/realtime"}}); recorder.Code != http.StatusUnprocessableEntity {
		t.Errorf("unpin twice: %d", recorder.Code)
	}
}

func TestSearchPaletteFragment(t *testing.T) {
	server, _, _ := fixture(t)
	if empty := local(t, server, "/search/results?q=+"); empty.status != http.StatusOK || empty.body != "" {
		t.Errorf("an empty query returns nothing: %d %q", empty.status, empty.body)
	}
	hits := local(t, server, "/search/results?q=digest")
	if !strings.Contains(hits.body, `href="/bugs/view/api/2026-12-01-API-001-digest-email-never-sends.md"`) || strings.Contains(hits.body, "<html") {
		t.Errorf("fragment:\n%s", hits.body)
	}
	if many := local(t, server, "/search/results?q=e"); !strings.Contains(many.body, `href="/missions?q=e"`) || strings.Count(many.body, `href="/missions/`) != 4 {
		t.Errorf("a long hit list stops at four and links to the rest:\n%s", many.body)
	}
	if none := local(t, server, "/search/results?q=zzzqqq"); !strings.Contains(none.body, "Nothing matches") {
		t.Errorf("no hits:\n%s", none.body)
	}
	if long := local(t, server, "/search?q="+strings.Repeat("a", 500)); long.status != http.StatusOK || !strings.Contains(long.body, `name="q" value="`+strings.Repeat("a", 200)+`"`) {
		t.Errorf("long query: %d", long.status)
	}
	page := local(t, server, "/missions")
	if !strings.Contains(page.body, `hx-get="/search/results"`) || !strings.Contains(page.body, `action="/search"`) {
		t.Error("the palette searches everything")
	}
}

func TestHandToAgentOnNeedsDocsAndReports(t *testing.T) {
	server, _, _ := fixture(t)
	needs := html.UnescapeString(local(t, server, "/needs").body)
	if !strings.Contains(needs, "Mission mail-outbox (") || !strings.Contains(needs, "Find the cause on the Arena (ssh arena)") || !strings.Contains(needs, "Suggest how to split or reword the goals in missions/nightly-sync.md.") {
		t.Error("needs cards carry prompts")
	}
	doc := html.UnescapeString(local(t, server, "/library/view/research/realtime/README.md").body)
	if !strings.Contains(doc, "Read ") || !strings.Contains(doc, "research/realtime/README.md (a pinned doc)") {
		t.Error("doc prompt")
	}
}
