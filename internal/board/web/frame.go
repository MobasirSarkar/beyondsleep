package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/query"
	"github.com/MobasirSarkar/beyondsleep/internal/board/secrets"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
)

type frame struct {
	key      string
	title    string
	subtitle string
	tools    []ui.Component
	body     []ui.Component
	code     int
}

func (s *Server) page(w http.ResponseWriter, r *http.Request, f frame) {
	view := s.feed.View()
	needs := board.Needs(view.Snapshot.Missions, view.Snapshot.Events)
	now := s.clock()
	page := ui.Page{
		Title:   f.title,
		Nav:     nav(f.key, len(needs)),
		Arena:   arenaState(view, now),
		Alerts:  alerts(needs, now),
		Head:    ui.PageHead{Title: f.title, Subtitle: f.subtitle, Tools: f.tools},
		Body:    f.body,
		Palette: ui.SearchPalette{Action: "/search", Results: "/search/results"},
		Live:    "/events?" + url.Values{"page": {r.URL.RequestURI()}, "v": {strconv.FormatUint(view.Version, 10)}}.Encode(),
	}
	if sink, isSink := w.(*liveSink); isSink {
		sink.page = &page
		return
	}
	code := f.code
	if code == 0 {
		code = http.StatusOK
	}
	s.writeStatus(w, code, page)
}

func (s *Server) problem(w http.ResponseWriter, r *http.Request, key, title string, err error) {
	code := http.StatusInternalServerError
	state := ui.Component(ui.ErrorState{Title: "This page could not be read", Text: "The board shows what it can; fix the cause and reload.", Detail: err.Error(), Retry: ui.WithLink{Link: ui.Link{Label: "Try again", Href: r.URL.RequestURI()}}})
	if queryErr, isQuery := errors.AsType[*query.Error](err); isQuery {
		code = http.StatusBadRequest
		state = ui.ErrorState{Title: "That filter does not work", Text: fmt.Sprintf("Check %q in the address.", queryErr.Key), Detail: queryErr.Error(), Retry: ui.WithLink{Link: ui.Link{Label: "Clear filters", Href: r.URL.Path}}}
	}
	if invalid, isInvalid := errors.AsType[*board.Invalid](err); isInvalid {
		code = http.StatusUnprocessableEntity
		state = ui.ErrorState{Title: "Nothing was written", Text: "Go back, fix the form and send it again.", Detail: invalid.Error(), Retry: ui.NoLink{}}
	}
	if exists, isExists := errors.AsType[*board.Exists](err); isExists {
		code = http.StatusConflict
		state = ui.ErrorState{Title: "Nothing was written", Text: exists.Name + " already exists; the board never overwrites a file.", Retry: ui.NoLink{}}
	}
	if bad, isBad := errors.AsType[*badRequest](err); isBad {
		code = http.StatusBadRequest
		state = ui.ErrorState{Title: "That request does not work", Text: bad.Error() + ".", Retry: ui.NoLink{}}
	}
	if found, isFound := errors.AsType[*secrets.Found](err); isFound {
		code = http.StatusUnprocessableEntity
		state = ui.ErrorState{Title: "Export blocked: it looks like it holds a secret", Text: "Nothing was written or sent. Remove the secret from the source file, then try again.", Detail: found.Error(), Retry: ui.NoLink{}}
	}
	if missing, isMissing := errors.AsType[*board.NotConfigured](err); isMissing {
		code = http.StatusOK
		state = ui.EmptyState{Icon: ui.IconWarning, Title: "Not set up yet", Text: missing.Error() + ".", Action: ui.NoLink{}}
	}
	s.page(w, r, frame{key: key, title: title, body: []ui.Component{ui.Card{Body: []ui.Component{state}}}, code: code})
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.page(w, r, frame{key: "", title: "Not found", code: http.StatusNotFound, body: []ui.Component{ui.Card{Body: []ui.Component{
		ui.EmptyState{Icon: ui.IconCrosshair, Title: "Nothing lives at this address", Text: r.URL.Path, Action: ui.WithLink{Link: ui.Link{Label: "Go to the overview", Href: "/"}}},
	}}}})
}

func nav(current string, needs int) ui.Nav {
	return ui.Nav{Current: current, Items: []ui.NavItem{
		{Key: "overview", Label: "Overview", Href: "/", Icon: ui.IconHouse},
		{Key: "missions", Label: "Missions", Href: "/missions", Icon: ui.IconCrosshair},
		{Key: "needs", Label: "Needs you", Href: "/needs", Icon: ui.IconHandWaving, Count: needs},
		{Key: "bugs", Label: "Bugs", Href: "/bugs", Icon: ui.IconBug},
		{Key: "library", Label: "Library", Href: "/library", Icon: ui.IconBooks},
		{Key: "reports", Label: "Reports", Href: "/reports", Icon: ui.IconFileText},
		{Key: "history", Label: "History", Href: "/history", Icon: ui.IconClockCounterClockwise},
		{Key: "base", Label: "Base", Href: "/base", Icon: ui.IconLaptop},
	}}
}

func arenaState(view board.View, now time.Time) ui.ArenaState {
	switch health := view.Health.(type) {
	case board.Waiting:
		return ui.ArenaWaiting{Host: view.Host}
	case board.Fresh:
		return ui.ArenaLive{Host: view.Host, Updated: health.At, Now: now}
	case board.Stale:
		return ui.ArenaStale{Host: view.Host, Updated: health.At, Now: now, Problem: health.Problem}
	case board.Down:
		return ui.ArenaDown{Host: view.Host, Problem: health.Problem}
	}
	return ui.ArenaWaiting{Host: view.Host}
}

func alerts(needs []board.Need, now time.Time) ui.Popover {
	popover := ui.Popover{Label: "Needs you", Title: "Needs you", Count: len(needs), All: ui.WithLink{Link: ui.Link{Label: "See all", Href: "/needs"}}}
	for _, need := range needs[:min(len(needs), 5)] {
		popover.Items = append(popover.Items, ui.PopItem{Badge: needBadge(need.Kind), Title: board.NeedName(need.Kind) + ": " + need.Mission.Slug, Sub: ago(now, need.Since), Href: "/missions/" + need.Mission.ID})
	}
	return popover
}

func needBadge(kind board.NeedKind) ui.Badge {
	switch kind.(type) {
	case board.BugReport:
		return ui.Badge{Icon: ui.IconBug, Tone: ui.Red{}}
	case board.OutOfLives:
		return ui.Badge{Icon: ui.IconHeartBreak, Tone: ui.Amber{}}
	case board.Stuck:
		return ui.Badge{Icon: ui.IconWarningCircle, Tone: ui.Pink{}}
	}
	return ui.Badge{Icon: ui.IconWarningCircle, Tone: ui.Pink{}}
}

func ago(now, then time.Time) string {
	if then.IsZero() {
		return "time unknown"
	}
	gap := now.Sub(then)
	switch {
	case gap < time.Minute:
		return "just now"
	case gap < time.Hour:
		return fmt.Sprintf("%d min ago", int(gap.Minutes()))
	case gap < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(gap.Hours()))
	}
	return fmt.Sprintf("%d d ago", int(gap.Hours()/24))
}
