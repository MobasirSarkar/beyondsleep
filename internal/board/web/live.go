package web

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
)

const (
	liveRecheck   = 30 * time.Second
	liveHeartbeat = 20 * time.Second
)

type liveSink struct {
	header http.Header
	page   *ui.Page
}

func (s *liveSink) Header() http.Header         { return s.header }
func (s *liveSink) Write(b []byte) (int, error) { return len(b), nil }
func (s *liveSink) WriteHeader(int)             {}

type rendered struct {
	html string
	sum  [sha256.Size]byte
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	target, err := livePage(r.URL.Query().Get("page"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	seen, _ := strconv.ParseUint(r.URL.Query().Get("v"), 10, 64)
	parts, version, err := s.liveParts(r, target)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	stream := http.NewResponseController(w)
	sent := map[string][sha256.Size]byte{}
	if seen == version {
		for id, part := range parts {
			sent[id] = part.sum
		}
	}
	recheck := time.NewTicker(liveRecheck)
	defer recheck.Stop()
	heartbeat := time.NewTicker(liveHeartbeat)
	defer heartbeat.Stop()
	for {
		if err := push(w, parts, sent); err != nil {
			return
		}
		if err := stream.Flush(); err != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			continue
		case <-s.feed.After(version):
		case <-recheck.C:
		}
		if parts, version, err = s.liveParts(r, target); err != nil {
			return
		}
	}
}

func push(w http.ResponseWriter, parts map[string]rendered, sent map[string][sha256.Size]byte) error {
	for id, part := range parts {
		if last, known := sent[id]; known && last == part.sum {
			continue
		}
		var event strings.Builder
		event.WriteString("event: r-" + id + "\n")
		for line := range strings.Lines(part.html) {
			event.WriteString("data: " + strings.TrimRight(line, "\r\n") + "\n")
		}
		event.WriteString("\n")
		if _, err := fmt.Fprint(w, event.String()); err != nil {
			return err
		}
		sent[id] = part.sum
	}
	return nil
}

func (s *Server) liveParts(r *http.Request, target *url.URL) (map[string]rendered, uint64, error) {
	version := s.feed.View().Version
	inner := r.Clone(r.Context())
	inner.URL, inner.RequestURI = target, target.RequestURI()
	sink := &liveSink{header: http.Header{}}
	s.mux.ServeHTTP(sink, inner)
	if sink.page == nil {
		return nil, 0, errors.New("live updates cover board pages only")
	}
	parts := map[string]rendered{}
	for _, part := range sink.page.LiveParts() {
		var out bytes.Buffer
		for _, component := range part.Body {
			if err := s.renderer.Render(&out, component); err != nil {
				return nil, 0, err
			}
		}
		parts[part.ID] = rendered{html: out.String(), sum: sha256.Sum256(out.Bytes())}
	}
	return parts, version, nil
}

func livePage(raw string) (*url.URL, error) {
	target, err := url.Parse(raw)
	if err != nil || target.Scheme != "" || target.Host != "" || target.User != nil || !strings.HasPrefix(target.Path, "/") || strings.HasPrefix(target.Path, "//") {
		return nil, errors.New("page: give a board path such as /missions")
	}
	return target, nil
}
