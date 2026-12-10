package web_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/board/web"
	"github.com/MobasirSarkar/beyondsleep/internal/leakcheck"
)

func TestMain(m *testing.M) {
	os.Exit(leakcheck.Main(m))
}

func TestGalleryAndAssets(t *testing.T) {
	server := newServer(t)
	for path, want := range map[string]string{
		"/ui":                              `<h1>Components</h1>`,
		"/ui/frame/charts":                 `aria-label="Clear rate`,
		"/assets/board.css":                "@font-face",
		"/assets/board.js":                 "data-copy",
		"/assets/fonts/geist.woff2":        "wOF2",
		"/assets/THIRD_PARTY_LICENSES.txt": "Phosphor",
	} {
		response := get(t, server, path, "127.0.0.1:7788")
		if response.status != http.StatusOK || !strings.Contains(response.body, want) {
			t.Errorf("%s: %d, missing %q", path, response.status, want)
		}
		if csp := response.header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe") {
			t.Errorf("%s: CSP %q", path, csp)
		}
	}
	if response := get(t, server, "/ui/frame/nope", "localhost:7788"); response.status != http.StatusNotFound {
		t.Errorf("unknown frame: %d", response.status)
	}
}

func TestOnlyLocalHostNamesAreServed(t *testing.T) {
	server := newServer(t)
	for host, want := range map[string]int{"127.0.0.1:7788": 200, "localhost:7788": 200, "[::1]:7788": 200, "evil.example": 421, "127.0.0.1.evil.example:7788": 421} {
		if response := get(t, server, "/ui", host); response.status != want {
			t.Errorf("%s: got %d, want %d", host, response.status, want)
		}
	}
}

func TestNoInlineScriptsOrStyles(t *testing.T) {
	body := get(t, newServer(t), "/ui", "127.0.0.1").body
	for _, banned := range []string{"<script>", " style=", "onclick=", "onload="} {
		if strings.Contains(body, banned) {
			t.Errorf("page holds %q, which the CSP blocks", banned)
		}
	}
}

func newServer(t *testing.T) http.Handler {
	t.Helper()
	renderer, err := ui.NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	return web.New(renderer, func() time.Time { return time.Date(2026, 12, 10, 23, 0, 0, 0, time.UTC) })
}

type reply struct {
	status int
	header http.Header
	body   string
}

func get(t *testing.T, handler http.Handler, path, host string) reply {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	request.Host = host
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return reply{status: recorder.Code, header: recorder.Header(), body: recorder.Body.String()}
}
