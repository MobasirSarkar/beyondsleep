package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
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
		ui.Card{Title: "Mission drafts", Flush: ui.Edge{}, Body: []ui.Component{ui.Region{ID: "drafts", Body: []ui.Component{s.draftTable(r.URL.Query())}}}},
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

func (s *Server) draftTable(values url.Values) ui.Component {
	view := s.feed.View()
	c := s.clockOf(view.Snapshot)
	drafts, err := s.config.ReadDrafts(c.now, arenaZone(view.Snapshot))
	if missing, isMissing := errors.AsType[*board.NotConfigured](err); isMissing {
		return ui.EmptyState{Icon: ui.IconFileText, Title: "No missions folder set", Text: "Add " + missing.Key + ": to board.yaml to write drafts from bugs.", Action: ui.NoLink{}}
	}
	if err != nil {
		return ui.Notes{Icon: ui.IconWarning, Text: err.Error()}
	}
	spec := list[board.Draft]{
		entity: board.Drafts, path: "/base",
		href:  func(d board.Draft) string { return draftPath + url.PathEscape(d.Name) },
		empty: ui.EmptyState{Icon: ui.IconFileText, Title: "No mission drafts", Text: "Open a bug and use Draft a mission from this bug.", Action: ui.WithLink{Link: ui.Link{Label: "Open bugs", Href: "/bugs"}}},
		columns: []column[board.Draft]{
			{label: "Draft", align: ui.Left{}, mobile: ui.Always{}, cell: func(d board.Draft) ui.Component {
				sub := board.DraftTitle(d)
				if broken, isBroken := d.Check.(board.Broken); isBroken {
					sub = broken.Problem
				}
				return ui.Text{Strong: d.Name, Sub: sub}
			}},
			{label: "Check", align: ui.Left{}, mobile: ui.Always{}, cell: func(d board.Draft) ui.Component {
				if _, isReady := d.Check.(board.Ready); isReady {
					return ui.Tag{Text: board.DraftCheckName(d.Check), Tone: ui.Green{}}
				}
				return ui.Tag{Text: board.DraftCheckName(d.Check), Tone: ui.Red{}}
			}},
			{label: "Repo", align: ui.Left{}, mobile: ui.WideOnly{}, cell: func(d board.Draft) ui.Component {
				if repo := board.DraftRepo(d); repo != "" {
					return ui.Pill{Text: repo}
				}
				return ui.Text{}
			}},
			{label: "Changed", align: ui.Right{}, mobile: ui.WideOnly{}, cell: func(d board.Draft) ui.Component {
				return ui.Mono{Text: d.Modified.In(c.zone).Format("2 Jan 15:04")}
			}},
		},
	}
	built, err := spec.build(drafts, values)
	if err != nil {
		return ui.Notes{Icon: ui.IconWarning, Text: err.Error()}
	}
	return built.Table
}

func (s *Server) findDraft(r *http.Request) (board.Draft, bool, error) {
	view := s.feed.View()
	drafts, err := s.config.ReadDrafts(s.clock(), arenaZone(view.Snapshot))
	if err != nil {
		return board.Draft{}, false, err
	}
	index := slices.IndexFunc(drafts, func(d board.Draft) bool { return d.Name == r.PathValue("name") })
	if index < 0 {
		return board.Draft{}, false, nil
	}
	return drafts[index], true, nil
}

func (s *Server) draft(w http.ResponseWriter, r *http.Request) {
	draft, found, err := s.findDraft(r)
	if err != nil {
		s.problem(w, r, "base", "Mission draft", err)
		return
	}
	if !found {
		s.notFound(w, r)
		return
	}
	text, err := s.config.DraftText(draft.Name)
	if err != nil {
		s.problem(w, r, "base", draft.Name, err)
		return
	}
	title := cmp.Or(board.DraftTitle(draft), draft.Name)
	shown := "missions/drafts/" + draft.Name
	s.page(w, r, frame{key: "base", title: title, subtitle: shown + " · " + board.DraftCheckName(draft.Check), body: []ui.Component{
		viewer(title, shown, source.Markdown{}, frontMatterAsCode(text), draftRawPath+url.PathEscape(draft.Name), outline(source.Headings(source.Markdown{}, text))),
	}})
}

func (s *Server) draftRaw(w http.ResponseWriter, r *http.Request) {
	draft, found, err := s.findDraft(r)
	if err != nil || !found {
		http.NotFound(w, r)
		return
	}
	text, err := s.config.DraftText(draft.Name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	raw(w, r, draft.Name, text)
}

// frontMatterAsCode fences a draft's YAML front matter, which Markdown would otherwise render as a heading.
func frontMatterAsCode(text string) string {
	body, isFenced := strings.CutPrefix(text, "---\n")
	if !isFenced {
		return text
	}
	front, rest, closed := strings.Cut(body, "\n---\n")
	if !closed {
		return text
	}
	return "```yaml\n" + front + "\n```\n\n" + rest
}
