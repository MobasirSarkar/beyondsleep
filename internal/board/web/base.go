package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
)

func (s *Server) base(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), repoTimeout)
	defer cancel()
	repos, err := board.ReadRepos(ctx, s.config.Workspace)
	if err != nil {
		s.problem(w, r, "base", "Base", err)
		return
	}
	table := ui.Table{Caption: "Repos", Pager: ui.Pager{Prev: ui.NoLink{}, Next: ui.NoLink{}}, Empty: ui.EmptyState{Icon: ui.IconFolder, Title: "No git repos in the workspace", Text: s.config.Workspace, Action: ui.NoLink{}}, Columns: []ui.Column{
		{Label: "Repo", Align: ui.Left{}, Sort: ui.NotSortable{}, Mobile: ui.Always{}},
		{Label: "Branch", Align: ui.Left{}, Sort: ui.NotSortable{}, Mobile: ui.WideOnly{}},
		{Label: "Unpushed", Align: ui.Left{}, Sort: ui.NotSortable{}, Mobile: ui.Always{}},
		{Label: "Changed files", Align: ui.Right{}, Sort: ui.NotSortable{}, Mobile: ui.WideOnly{}},
	}}
	unpushed := ui.Timeline{}
	for _, repo := range repos {
		table.Rows = append(table.Rows, ui.Row{Cells: []ui.Component{ui.Text{Strong: repo.Name}, ui.Mono{Text: repo.Branch}, trackingTag(repo.Track), ui.Mono{Text: strconv.Itoa(repo.Changed)}}})
		if tracked, isTracked := repo.Track.(board.Tracked); isTracked {
			for _, commit := range tracked.Unpushed {
				unpushed.Items = append(unpushed.Items, ui.TimelineItem{Title: commit.Subject, Detail: repo.Name + " · " + commit.Hash, At: ago(s.clock(), commit.At), Mark: ui.Now{}})
			}
		}
	}
	commits := ui.Component(unpushed)
	if len(unpushed.Items) == 0 {
		commits = ui.EmptyState{Icon: ui.IconCheckCircle, Title: "Every commit is pushed", Action: ui.NoLink{}}
	}
	s.page(w, r, frame{key: "base", title: "Base", subtitle: "This laptop: git repos and mission drafts in " + s.config.Workspace + ".", body: []ui.Component{
		ui.Card{Title: "Mission drafts", Flush: ui.Edge{}, Body: []ui.Component{ui.Region{ID: "drafts", Body: []ui.Component{s.draftTable()}}}},
		ui.Grid{Columns: ui.MainAndSide{}, Items: []ui.Component{
			ui.Card{Title: "Repos", Flush: ui.Edge{}, Body: []ui.Component{ui.Region{ID: "repos", Body: []ui.Component{table}}}},
			ui.Card{Title: "Unpushed commits", Body: []ui.Component{ui.Region{ID: "unpushed", Body: []ui.Component{commits}}}},
		}},
	}})
}

func trackingTag(track board.Tracking) ui.Component {
	switch t := track.(type) {
	case board.Tracked:
		if t.Ahead == 0 && t.Behind == 0 {
			return ui.Tag{Text: "in sync", Tone: ui.Green{}}
		}
		return ui.Tag{Text: fmt.Sprintf("%d ahead, %d behind", t.Ahead, t.Behind), Tone: ui.Amber{}}
	case board.NoUpstream:
		return ui.Tag{Text: "no upstream", Tone: ui.Neutral{}}
	case board.RepoError:
		return ui.Tag{Text: t.Problem, Tone: ui.Red{}}
	}
	return ui.Tag{Text: "unknown", Tone: ui.Neutral{}}
}

func (s *Server) draftTable() ui.Component {
	view := s.feed.View()
	c := s.clockOf(view.Snapshot)
	drafts, err := s.config.ReadDrafts(c.now, arenaZone(view.Snapshot))
	if missing, isMissing := errors.AsType[*board.NotConfigured](err); isMissing {
		return ui.EmptyState{Icon: ui.IconFileText, Title: "No missions folder set", Text: "Add " + missing.Key + ": to board.yaml to write drafts from bugs.", Action: ui.NoLink{}}
	}
	if err != nil {
		return ui.Notes{Icon: ui.IconWarning, Text: err.Error()}
	}
	table := ui.Table{Caption: "Mission drafts", Pager: ui.Pager{Prev: ui.NoLink{}, Next: ui.NoLink{}}, Empty: ui.EmptyState{Icon: ui.IconFileText, Title: "No mission drafts", Text: "Open a bug and use Draft a mission from this bug.", Action: ui.WithLink{Link: ui.Link{Label: "Open bugs", Href: "/bugs"}}}, Columns: []ui.Column{
		{Label: "Draft", Align: ui.Left{}, Sort: ui.NotSortable{}, Mobile: ui.Always{}},
		{Label: "Check", Align: ui.Left{}, Sort: ui.NotSortable{}, Mobile: ui.Always{}},
		{Label: "Repo", Align: ui.Left{}, Sort: ui.NotSortable{}, Mobile: ui.WideOnly{}},
		{Label: "Changed", Align: ui.Right{}, Sort: ui.NotSortable{}, Mobile: ui.WideOnly{}},
	}}
	for _, draft := range drafts {
		name := ui.Text{Strong: draft.Name}
		check, repo := ui.Component(nil), ui.Component(ui.Text{})
		switch result := draft.Check.(type) {
		case board.Ready:
			name.Sub = result.Title
			check, repo = ui.Tag{Text: "ready to start", Tone: ui.Green{}}, ui.Pill{Text: result.Repo}
		case board.Broken:
			name.Sub = result.Problem
			check = ui.Tag{Text: "does not parse", Tone: ui.Red{}}
		}
		table.Rows = append(table.Rows, ui.Row{Cells: []ui.Component{name, check, repo, ui.Mono{Text: draft.Modified.In(c.zone).Format("2 Jan 15:04")}}})
	}
	return table
}
