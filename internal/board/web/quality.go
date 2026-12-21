package web

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

func (s *Server) quality(w http.ResponseWriter, r *http.Request) {
	cards := []ui.Component{}
	add := func(name string, unreadable []ui.Problem, notes []ui.Problem, err error) {
		body := []ui.Component{}
		if err != nil {
			body = append(body, ui.Notes{Icon: ui.IconWarning, Text: err.Error()})
		}
		body = append(body, ui.UnreadableRows{Source: name, Rows: unreadable})
		if len(notes) > 0 {
			body = append(body, ui.UnreadableRows{Source: name + " unknown values", Rows: notes})
		}
		cards = append(cards, ui.Card{Title: name, Count: strconv.Itoa(len(unreadable) + len(notes)), Body: body})
	}
	bugs, err := s.config.ReadBugs()
	add("Bugs", problems(bugs.Unreadable), noteProblems(bugs.Notes), err)
	library, err := s.config.ReadLibrary()
	add("Library", problems(library.Unreadable), noteProblems(library.Notes), err)
	reports, err := s.config.ReadReports()
	add("Reports", problems(reports.Unreadable), noteProblems(reports.Notes), err)
	corrupt := []ui.Problem{}
	for _, row := range s.feed.View().Snapshot.Corrupt {
		corrupt = append(corrupt, ui.Problem{Path: row.Table + " " + row.Row, Reason: row.Error})
	}
	add("Arena", corrupt, nil, nil)
	s.page(w, r, frame{key: "", title: "Data quality", subtitle: "Rows the board could not read, and values it did not know.", body: []ui.Component{ui.Region{ID: "quality", Body: []ui.Component{ui.Grid{Columns: ui.Two{}, Items: cards}}}}})
}

func problems(rows []source.Unreadable) []ui.Problem {
	out := []ui.Problem{}
	for _, row := range rows {
		out = append(out, ui.Problem{Path: row.Path, Reason: row.Reason})
	}
	return out
}

func noteProblems(notes []source.Note) []ui.Problem {
	out := []ui.Problem{}
	for _, note := range notes {
		reason := fmt.Sprintf("%s: unknown value %q", note.Field, note.Value)
		if note.Value == "" {
			reason = note.Field + ": missing"
		}
		out = append(out, ui.Problem{Path: note.Path, Reason: reason})
	}
	return out
}

func toughestStages(events []status.Event, nights []status.Night) []stageTally {
	since := time.Time{}
	if len(nights) > 0 {
		since, _ = time.Parse(time.RFC3339, nights[0].Starts)
	}
	byStage := map[string]*stageTally{}
	ordered := slices.Clone(events)
	slices.SortFunc(ordered, func(a, b status.Event) int { return strings.Compare(a.ID, b.ID) })
	for _, event := range ordered {
		at, err := time.Parse(time.RFC3339, event.At)
		failure := event.Cause.Kind == "ci_red" || event.Cause.Kind == "checkpoint_failed" || event.To.Name == "stuck"
		if err != nil || at.Before(since) || !failure {
			continue
		}
		entry, found := byStage[event.From]
		if !found {
			entry = &stageTally{stage: event.From}
			byStage[event.From] = entry
		}
		entry.failures++
	}
	tallies := []stageTally{}
	for _, entry := range byStage {
		tallies = append(tallies, *entry)
	}
	slices.SortFunc(tallies, func(a, b stageTally) int {
		return cmp.Or(cmp.Compare(b.failures, a.failures), strings.Compare(a.stage, b.stage))
	})
	return tallies
}

func toughest(events []status.Event, nights []status.Night) ui.Component {
	table := ui.Table{Caption: "Toughest stages", Pager: ui.Pager{Prev: ui.NoLink{}, Next: ui.NoLink{}}, Empty: ui.EmptyState{Icon: ui.IconTrophy, Title: "No setbacks in this range", Action: ui.NoLink{}}, Columns: []ui.Column{
		{Label: "Stage", Align: ui.Left{}, Sort: ui.NotSortable{}, Mobile: ui.Always{}},
		{Label: "Setbacks", Align: ui.Right{}, Sort: ui.NotSortable{}, Mobile: ui.Always{}},
	}}
	for _, entry := range toughestStages(events, nights) {
		table.Rows = append(table.Rows, ui.Row{Cells: []ui.Component{stateTag(status.State{Name: entry.stage}), ui.Mono{Text: strconv.Itoa(entry.failures)}}})
	}
	return table
}
