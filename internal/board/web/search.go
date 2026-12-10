package web

import (
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/query"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

const (
	searchLimit = 200
	pageHits    = 10
	paletteHits = 4
)

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	text := searchText(r)
	results := s.searchResultsFor(text, pageHits)
	subtitle := "Missions, bugs, library and reports."
	if text != "" {
		subtitle = "Matches for " + strconv.Quote(text) + ", newest first."
	}
	s.page(w, r, frame{key: "search", title: "Search", subtitle: subtitle, body: []ui.Component{
		ui.FilterBar{Action: "/search", Search: ui.SearchBox{Name: "q", Value: text, Placeholder: "Search missions, bugs, library, reports", Label: "Search everything"}},
		ui.Card{Body: []ui.Component{results}},
	}})
}

func (s *Server) searchResults(w http.ResponseWriter, r *http.Request) {
	text := searchText(r)
	if text == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		return
	}
	s.write(w, s.searchResultsFor(text, paletteHits))
}

func searchText(r *http.Request) string {
	text := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(text) > searchLimit {
		text = text[:searchLimit]
	}
	return text
}

func (s *Server) searchResultsFor(text string, limit int) ui.SearchResults {
	results := ui.SearchResults{Query: text, Empty: ui.EmptyState{Icon: ui.IconMagnifyingGlass, Title: "Type a word to search", Action: ui.NoLink{}}}
	if text == "" {
		return results
	}
	results.Empty = ui.EmptyState{Icon: ui.IconMagnifyingGlass, Title: "Nothing matches " + strconv.Quote(text), Text: "Search reads titles, ids, paths and headings.", Action: ui.NoLink{}}
	values := url.Values{"q": {text}}
	missions := s.feed.View().Snapshot.Missions
	add := func(group ui.SearchGroup, list string) {
		if group.Total == 0 {
			return
		}
		if group.Total > len(group.Hits) {
			group.More = ui.Link{Label: "All " + strconv.Itoa(group.Total), Href: list + "?" + values.Encode()}
		}
		results.Groups = append(results.Groups, group)
	}
	add(hits(board.Missions, missions, values, limit, ui.SearchGroup{Title: "Missions", Icon: ui.IconCrosshair}, func(m status.Mission) ui.SearchHit {
		return ui.SearchHit{Title: m.Title, Sub: m.Slug, Href: "/missions/" + m.ID, Tag: stateTag(m.State)}
	}), "/missions")
	if bugs, err := s.config.ReadBugs(); err == nil {
		add(hits(board.Bugs, bugs.Rows, values, limit, ui.SearchGroup{Title: "Bugs", Icon: ui.IconBug}, func(b source.Bug) ui.SearchHit {
			return ui.SearchHit{Title: b.Title, Sub: b.Path, Href: "/bugs/view/" + b.Path, Tag: statusTag(b.Status)}
		}), "/bugs")
	}
	if docs, err := s.config.ReadLibrary(); err == nil {
		add(hits(board.Docs, docs.Rows, values, limit, ui.SearchGroup{Title: "Library", Icon: ui.IconBooks}, func(d source.Doc) ui.SearchHit {
			return ui.SearchHit{Title: d.Title, Sub: d.Path, Href: "/library/view/" + d.Path, Tag: ui.Pill{Text: board.FormatName(d.Format)}}
		}), "/library")
	}
	if reports, err := s.config.ReadReports(); err == nil {
		add(hits(board.Reports, reports.Rows, values, limit, ui.SearchGroup{Title: "Reports", Icon: ui.IconFileText}, func(r source.Report) ui.SearchHit {
			return ui.SearchHit{Title: r.Title, Sub: path.Base(r.Path), Href: "/reports/view/" + reportID(r), Tag: ui.Pill{Text: board.OriginName(r.Origin)}}
		}), "/reports")
	}
	return results
}

func hits[T any](entity query.Entity[T], rows []T, values url.Values, limit int, group ui.SearchGroup, hit func(T) ui.SearchHit) ui.SearchGroup {
	q, err := query.Parse(entity, values)
	if err != nil {
		return group
	}
	matched := query.Matching(entity, rows, q)
	group.Total = len(matched)
	for _, row := range matched[:min(limit, len(matched))] {
		group.Hits = append(group.Hits, hit(row))
	}
	return group
}
