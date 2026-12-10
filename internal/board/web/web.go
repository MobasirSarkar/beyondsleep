package web

import (
	"bytes"
	"crypto/rand"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
)

type Server struct {
	renderer *ui.Renderer
	clock    func() time.Time
	config   board.Config
	feed     *board.Feed
	mux      *http.ServeMux
	token    string
	writes   sync.Mutex
}

type Options struct {
	Renderer *ui.Renderer
	Clock    func() time.Time
	Config   board.Config
	Feed     *board.Feed
}

const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'self'"

func New(options Options) *Server {
	server := &Server{renderer: options.Renderer, clock: options.Clock, config: options.Config, feed: options.Feed, mux: http.NewServeMux(), token: rand.Text()}
	server.mux.Handle("GET /assets/", http.StripPrefix("/assets/", assets()))
	server.mux.HandleFunc("GET /ui", server.gallery)
	server.mux.HandleFunc("GET /ui/frame/{section}", server.frame)
	server.mux.HandleFunc("GET /{$}", server.overview)
	server.mux.HandleFunc("GET /missions", server.missions)
	server.mux.HandleFunc("GET /missions/{id}", server.mission)
	server.mux.HandleFunc("GET /needs", server.needs)
	server.mux.HandleFunc("GET /bugs", server.bugs)
	server.mux.HandleFunc("GET /bugs/view/{path...}", server.bug)
	server.mux.HandleFunc("GET /library", server.library)
	server.mux.HandleFunc("GET /library/view/{path...}", server.doc)
	server.mux.HandleFunc("GET /library/raw/{path...}", server.docRaw)
	server.mux.HandleFunc("GET /reports", server.reports)
	server.mux.HandleFunc("GET /reports/view/{id}", server.report)
	server.mux.HandleFunc("GET /reports/raw/{id}", server.reportRaw)
	server.mux.HandleFunc("GET /history", server.history)
	server.mux.HandleFunc("GET /base", server.base)
	server.mux.HandleFunc("GET /quality", server.quality)
	server.mux.HandleFunc("GET /events", server.events)
	server.mux.HandleFunc("GET /export/{file}", server.export)
	server.mux.HandleFunc("GET /make/{file}", server.makeReport)
	server.mux.HandleFunc("POST /make/save", server.saveReport)
	server.mux.HandleFunc("GET /search", server.search)
	server.mux.HandleFunc("GET /search/results", server.searchResults)
	server.mux.HandleFunc("GET /bugs/new", server.bugForm)
	server.mux.HandleFunc("POST /bugs/new", server.newBug)
	server.mux.HandleFunc("POST /missions/drafts", server.newDraft)
	server.mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	server.mux.HandleFunc("POST /library/pins", server.changePin)
	server.mux.HandleFunc("/", server.notFound)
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
	s.page(w, r, frame{key: "ui", title: "Components", subtitle: "Every board component in every state.", body: []ui.Component{ui.Gallery{Sections: ui.GallerySections(now), Frame: "/ui/frame"}}})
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
	s.writeStatus(w, http.StatusOK, component)
}

func (s *Server) writeStatus(w http.ResponseWriter, code int, component ui.Component) {
	var page bytes.Buffer
	if err := s.renderer.Render(&page, component); err != nil {
		http.Error(w, "render failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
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
