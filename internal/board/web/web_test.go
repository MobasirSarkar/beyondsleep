package web_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/board/web"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
	"github.com/MobasirSarkar/beyondsleep/internal/stream"
	"github.com/MobasirSarkar/beyondsleep/pkg/leakcheck"
)

var now = time.Date(2026, 12, 11, 2, 30, 0, 0, time.UTC)

type fixtureArena struct {
	snapshot status.Snapshot
	err      error
}

type reply struct {
	status int
	header http.Header
	body   string
}

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

func (a *fixtureArena) Sync(context.Context, source.Cursor) (status.Snapshot, error) {
	snapshot := a.snapshot
	snapshot.Missions = slices.Clone(snapshot.Missions)
	snapshot.Events = slices.Clone(snapshot.Events)
	return snapshot, a.err
}

func (a *fixtureArena) Follow(ctx context.Context, _ func(stream.Event) error) error {
	<-ctx.Done()
	return ctx.Err()
}

func (a *fixtureArena) Host() string { return "arena" }

func fixture(t *testing.T) (http.Handler, *fixtureArena, *board.Feed) {
	t.Helper()
	return fixtureAt(t, fixtureCopy(t))
}

func writableFixture(t *testing.T) (http.Handler, *fixtureArena, *board.Feed, string) {
	t.Helper()
	dir := fixtureCopy(t)
	handler, arena, feed := fixtureAt(t, dir)
	return handler, arena, feed, dir
}

// fixtureCopy pins every file time: undated docs take their date from it, and a checkout sets it to the clone time.
func fixtureCopy(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "fixture")
	if err := os.CopyFS(dir, os.DirFS("testdata/fixture")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	pinned := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if err := fs.WalkDir(root.FS(), ".", func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return root.Chtimes(path, pinned, pinned)
	}); err != nil {
		t.Fatal(err)
	}
	return dir
}

func fixtureAt(t *testing.T, dir string) (http.Handler, *fixtureArena, *board.Feed) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "snapshot.json"))
	if err != nil {
		t.Fatal(err)
	}
	arena := &fixtureArena{}
	if err := json.Unmarshal(raw, &arena.snapshot); err != nil {
		t.Fatal(err)
	}
	config, err := board.ParseConfig([]byte("arena:\n  host: arena\nworkspace: "+dir+"/workspace\nbugs: ms/bugs\nreports: ms/reports\npins: ms/board-pins.yaml\nmissions: ms/missions\nexternal: ["+dir+"/downloads]\n"), dir)
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := ui.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	feed := board.NewFeed(arena, func() time.Time { return now })
	_ = feed.Refresh(t.Context())
	return web.New(web.Options{Renderer: renderer, Clock: func() time.Time { return now }, Config: config, Feed: feed}), arena, feed
}

func get(t *testing.T, handler http.Handler, path, host string) reply {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	request.Host = host
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return reply{status: recorder.Code, header: recorder.Header(), body: recorder.Body.String()}
}

func local(t *testing.T, handler http.Handler, path string) reply {
	t.Helper()
	return get(t, handler, path, "127.0.0.1:7777")
}

func TestEveryPageRendersFromFixtures(t *testing.T) {
	server, _, _ := fixture(t)
	for path, wants := range map[string][]string{
		"/":                  {"Clears tonight", "Read the mail outbox in tests", "Send the daily digest email", `data-region="stats"`, "Arena live"},
		"/missions":          {"9 missions on arena", "Export any table as CSV", "stuck", "waiting CI"},
		"/needs":             {"4 missions wait for you", "Port 5432 refuses connections", "The deadline passed.", "The mission used up its limit.", "The player crashed."},
		"/bugs":              {"API-001", "Digest email never sends", "in progress", "4 bug files"},
		"/library":           {"Realtime quality", "Join trace", "research/realtime/"},
		"/reports":           {"External · team.example.com", "Confidential", "Older export", "Beyond · night"},
		"/history":           {"Toughest stages", "Outcomes per night", "7 nights"},
		"/history?nights=14": {"last 14 nights"},
		"/base":              {"No git repos in the workspace", "No mission drafts"},
		"/bugs/new":          {"Save bug file", "<option>api</option>", "<option>web</option>"},
		"/search?q=digest":   {"Send the daily digest email", "API-001: Digest email never sends", "Missions", "Bugs"},
		"/search":            {"Type a word to search"},
		"/quality":           {"web/2026-12-09-notes-without-table.md", "status: missing", "unknown state"},
		"/ui":                {"Components"},
	} {
		response := local(t, server, path)
		if response.status != http.StatusOK {
			t.Errorf("%s: status %d", path, response.status)
		}
		for _, want := range wants {
			if !strings.Contains(response.body, want) {
				t.Errorf("%s: missing %q", path, want)
			}
		}
		for _, broken := range []string{"<no value>", "%!", "ZgotmplZ", "<nil>", "$", "USD", "budget"} {
			if strings.Contains(response.body, broken) {
				t.Errorf("%s: holds %q", path, broken)
			}
		}
	}
}

func TestMissionFiltersAndDetail(t *testing.T) {
	server, arena, _ := fixture(t)
	won := local(t, server, "/missions?state=won")
	if !strings.Contains(won.body, "Send the daily digest email") || strings.Contains(won.body, "Export any table as CSV") || !strings.Contains(won.body, "State: won") {
		t.Errorf("state filter:\n%s", won.body)
	}
	if !strings.Contains(won.body, `data-filter-apply disabled>`) {
		t.Error("Apply must render disabled: the page already shows the applied filters, and enabling it first makes it flicker")
	}
	if response := local(t, server, "/missions?deadline.from=x"); response.status != http.StatusBadRequest || !strings.Contains(response.body, "That filter does not work") {
		t.Errorf("bad filter: %d", response.status)
	}
	digest := arena.snapshot.Missions[0]
	detail := local(t, server, "/missions/"+digest.ID)
	for _, want := range []string{"Open PR #42", "https://github.com/example/api/pull/42", "CI red: test (ubuntu)", "flag digest_v2 in config", "Met: "} {
		if !strings.Contains(detail.body, want) {
			t.Errorf("detail lacks %q", want)
		}
	}
	if response := local(t, server, "/missions/not-an-id"); response.status != http.StatusNotFound {
		t.Errorf("unknown mission: %d", response.status)
	}
}

func TestFilesAreServedOnlyWhenListed(t *testing.T) {
	server, _, _ := fixture(t)
	bug := local(t, server, "/bugs/view/api/2026-12-01-API-001-digest-email-never-sends.md")
	if bug.status != http.StatusOK || !strings.Contains(bug.body, "lib/digest/mailer.ex:42") {
		t.Errorf("bug view: %d", bug.status)
	}
	framed := local(t, server, "/library/view/research/realtime/2026-12-02-join-trace.html")
	if !strings.Contains(framed.body, `sandbox=""`) || !strings.Contains(framed.body, `src="/library/raw/research/realtime/2026-12-02-join-trace.html"`) {
		t.Errorf("html doc must load in a sandboxed frame:\n%s", framed.body)
	}
	raw := local(t, server, "/library/raw/research/realtime/2026-12-02-join-trace.html?download=1")
	if csp := raw.header.Get("Content-Security-Policy"); !strings.HasPrefix(csp, "sandbox;") || strings.Contains(csp, "script-src") {
		t.Errorf("raw CSP: %q", csp)
	}
	if disposition := raw.header.Get("Content-Disposition"); disposition != `attachment; filename=2026-12-02-join-trace.html` {
		t.Errorf("disposition: %q", disposition)
	}
	for _, path := range []string{
		"/library/view/ms/board-pins.yaml", "/library/raw/ms/bugs/api/2026-12-01-API-001-digest-email-never-sends.md",
		"/bugs/view/../board-pins.yaml", "/library/raw/%2e%2e/snapshot.json", "/reports/raw/0000000000000000",
	} {
		if response := local(t, server, path); response.status != http.StatusNotFound && response.status != http.StatusTemporaryRedirect {
			t.Errorf("%s: got %d, want 404", path, response.status)
		}
	}
	reports := local(t, server, "/reports")
	id := strings.Split(strings.Split(reports.body, `/reports/view/`)[1], `"`)[0]
	report := local(t, server, "/reports/view/"+id)
	if report.status != http.StatusOK || !strings.Contains(report.body, "Posts tasks") {
		t.Errorf("report view: %d", report.status)
	}
}

func TestArenaHealthShowsOnEveryPage(t *testing.T) {
	server, arena, feed := fixture(t)
	arena.err = errors.New("ssh: connect to host arena: Connection refused")
	_ = feed.Refresh(t.Context())
	page := local(t, server, "/missions")
	if !strings.Contains(page.body, "Arena stale") || !strings.Contains(page.body, "Connection refused") || !strings.Contains(page.body, "Export any table as CSV") {
		t.Errorf("a failed poll keeps the last snapshot and shows it is stale:\n%s", page.body)
	}
	if count := strings.Count(page.body, `class="stale-bar`); count != 1 {
		t.Errorf("the stale bar shows %d times", count)
	}
}

func TestGalleryAndAssets(t *testing.T) {
	server, _, _ := fixture(t)
	for path, want := range map[string]string{
		"/ui":                              `<h1>Components</h1>`,
		"/ui/frame/charts":                 `aria-label="Clear rate`,
		"/assets/board.css":                "@font-face",
		"/assets/board.js":                 "data-copy",
		"/assets/htmx.min.js":              "htmx",
		"/assets/fonts/geist.woff2":        "wOF2",
		"/assets/THIRD_PARTY_LICENSES.txt": "htmx",
	} {
		response := local(t, server, path)
		if response.status != http.StatusOK || !strings.Contains(response.body, want) {
			t.Errorf("%s: %d, missing %q", path, response.status, want)
		}
		if csp := response.header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe") {
			t.Errorf("%s: CSP %q", path, csp)
		}
	}
	if response := local(t, server, "/ui/frame/nope"); response.status != http.StatusNotFound {
		t.Errorf("unknown frame: %d", response.status)
	}
}

func TestOnlyLocalHostNamesAreServed(t *testing.T) {
	server, _, _ := fixture(t)
	for host, want := range map[string]int{"127.0.0.1:7788": 200, "localhost:7788": 200, "[::1]:7788": 200, "evil.example": 421, "127.0.0.1.evil.example:7788": 421} {
		if response := get(t, server, "/ui", host); response.status != want {
			t.Errorf("%s: got %d, want %d", host, response.status, want)
		}
	}
}

func TestNoInlineScriptsOrStyles(t *testing.T) {
	server, _, _ := fixture(t)
	for _, path := range []string{"/", "/missions", "/needs", "/bugs", "/library", "/reports", "/history", "/ui"} {
		body := local(t, server, path).body
		for _, banned := range []string{"<script>", " style=", "onclick=", "onload=", "hx-on"} {
			if strings.Contains(body, banned) {
				t.Errorf("%s holds %q, which the CSP blocks", path, banned)
			}
		}
	}
}

func TestListLinksKeepTheQuery(t *testing.T) {
	server, arena, feed := fixture(t)
	template := arena.snapshot.Missions[0]
	arena.snapshot.Missions = nil
	for index := range 60 {
		mission := template
		mission.ID = fmt.Sprintf("019b0a00-0000-7000-8000-%012d", index)
		mission.Title = fmt.Sprintf("Mission %02d", index)
		arena.snapshot.Missions = append(arena.snapshot.Missions, mission)
	}
	_ = feed.Refresh(t.Context())
	paged := local(t, server, "/missions?size=10&page=3&state=won").body
	for _, want := range []string{`href="/missions?page=2&amp;size=10&amp;state=won"`, `href="/missions?page=4&amp;size=10&amp;state=won"`, `href="/missions?page=6&amp;size=10&amp;state=won"`, `aria-current="page">3<`, `class="gap"`, `value="won" checked`, "Showing <b>21–30</b> of <b>60</b>"} {
		if !strings.Contains(paged, want) {
			t.Errorf("page 3 lacks %s", want)
		}
	}
	if strings.Contains(paged, `href="/missions?page=5&amp;size=10&amp;state=won"`) {
		t.Error("page 5 is outside the window around page 3")
	}
	for current, next := range map[string]string{
		"/missions":             `href="/missions?sort=title"`,
		"/missions?sort=title":  `href="/missions?sort=-title"`,
		"/missions?sort=-title": `href="/missions"`,
	} {
		if body := local(t, server, current).body; !strings.Contains(body, next) {
			t.Errorf("%s: the Mission header must link to %s", current, next)
		}
	}
}
