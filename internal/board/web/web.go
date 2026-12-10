package web

import (
	"bytes"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
)

type Server struct {
	renderer *ui.Renderer
	clock    func() time.Time
	mux      *http.ServeMux
}

const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'self'"

func New(renderer *ui.Renderer, clock func() time.Time) *Server {
	server := &Server{renderer: renderer, clock: clock, mux: http.NewServeMux()}
	server.mux.Handle("GET /assets/", http.StripPrefix("/assets/", assets()))
	server.mux.HandleFunc("GET /ui", server.gallery)
	server.mux.HandleFunc("GET /ui/frame/{section}", server.frame)
	return server
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !localHost(r.Host) {
		http.Error(w, "this board answers only on 127.0.0.1 or localhost", http.StatusMisdirectedRequest)
		return
	}
	header := w.Header()
	header.Set("Content-Security-Policy", contentSecurityPolicy)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cross-Origin-Opener-Policy", "same-origin")
	header.Set("Cross-Origin-Resource-Policy", "same-origin")
	header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) gallery(w http.ResponseWriter, r *http.Request) {
	now := s.clock()
	sections := ui.GallerySections(now)
	page := ui.Page{
		Title: "Components",
		Nav:   Nav("ui"),
		Arena: ui.ArenaLive{Host: "arena", Updated: now.Add(-12 * time.Second), Now: now},
		Alerts: ui.Popover{Label: "Needs you", Title: "Needs you", Count: 2, All: ui.WithLink{Link: ui.Link{Label: "See all", Href: "/ui#needs"}}, Items: []ui.PopItem{
			{Badge: ui.Badge{Icon: ui.IconBug, Tone: ui.Red{}}, Title: "Bug report on daily-digest", Sub: "3 h ago", Href: "/ui#needs"},
			{Badge: ui.Badge{Icon: ui.IconHeartBreak, Tone: ui.Amber{}}, Title: "Out of lives: nightly-sync", Sub: "1 d ago", Href: "/ui#needs"},
		}},
		Head:    ui.PageHead{Title: "Components", Subtitle: "Every board component in every state."},
		Body:    []ui.Component{ui.Gallery{Sections: sections, Frame: "/ui/frame"}},
		Palette: ui.SearchPalette{Action: "/ui"},
	}
	s.write(w, page)
}

func (s *Server) frame(w http.ResponseWriter, r *http.Request) {
	for _, section := range ui.GallerySections(s.clock()) {
		if section.ID == r.PathValue("section") {
			s.write(w, section)
			return
		}
	}
	http.NotFound(w, r)
}

func (s *Server) write(w http.ResponseWriter, component ui.Component) {
	var page bytes.Buffer
	if err := s.renderer.Render(&page, component); err != nil {
		http.Error(w, "render failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(page.Bytes())
}

func assets() http.Handler {
	files := http.FileServerFS(ui.Assets())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}

func localHost(host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = host
	}
	return name == "127.0.0.1" || strings.EqualFold(name, "localhost") || name == "[::1]" || name == "::1"
}

func Nav(current string) ui.Nav {
	return ui.Nav{Current: current, Items: []ui.NavItem{
		{Key: "overview", Label: "Overview", Href: "/", Icon: ui.IconHouse},
		{Key: "missions", Label: "Missions", Href: "/missions", Icon: ui.IconCrosshair},
		{Key: "needs", Label: "Needs you", Href: "/needs", Icon: ui.IconHandWaving, Count: 2},
		{Key: "bugs", Label: "Bugs", Href: "/bugs", Icon: ui.IconBug},
		{Key: "library", Label: "Library", Href: "/library", Icon: ui.IconBooks},
		{Key: "reports", Label: "Reports", Href: "/reports", Icon: ui.IconFileText},
		{Key: "history", Label: "History", Href: "/history", Icon: ui.IconClockCounterClockwise},
		{Key: "base", Label: "Base", Href: "/base", Icon: ui.IconLaptop},
	}}
}
