package web

import (
	"fmt"
	"net/http"
	"slices"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
)

func (s *Server) bugs(w http.ResponseWriter, r *http.Request) {
	result, err := s.config.ReadBugs()
	if err != nil {
		s.problem(w, r, "bugs", "Bugs", err)
		return
	}
	spec := list[source.Bug]{
		entity: board.Bugs, path: "/bugs", search: "Search bugs",
		href:  func(b source.Bug) string { return "/bugs/view/" + b.Path },
		empty: ui.EmptyState{Icon: ui.IconBug, Title: "No bugs match", Text: "Clear a filter to see more.", Action: ui.WithLink{Link: ui.Link{Label: "Clear filters", Href: "/bugs"}}},
		columns: []column[source.Bug]{
			{label: "ID", sort: "key", align: ui.Left{}, mobile: ui.WideOnly{}, cell: bugIDCell},
			{label: "Bug", sort: "title", align: ui.Left{}, mobile: ui.Always{}, cell: func(b source.Bug) ui.Component { return ui.Text{Strong: b.Title, Sub: b.Path} }},
			{label: "Status", sort: "status", align: ui.Left{}, mobile: ui.Always{}, cell: func(b source.Bug) ui.Component { return statusTag(b.Status) }},
			{label: "Severity", sort: "severity", align: ui.Left{}, mobile: ui.WideOnly{}, cell: func(b source.Bug) ui.Component { return severityTag(b.Severity) }},
			{label: "Found", sort: "found", align: ui.Right{}, mobile: ui.WideOnly{}, cell: func(b source.Bug) ui.Component { return ui.PlainText{Text: dateText(b.Found)} }},
		},
	}
	built, err := spec.build(result.Rows, r.URL.Query())
	if err != nil {
		s.problem(w, r, "bugs", "Bugs", err)
		return
	}
	tools := append([]ui.Component{ui.LinkButton{Link: ui.Link{Label: "New bug", Href: "/bugs/new", Icon: ui.IconPlus}, Style: ui.Primary{}}, s.exportMenu("bugs", r)}, s.reportTools("Bug digest", "bugs", withoutPaging(r.URL.Query()))...)
	s.page(w, r, frame{key: "bugs", title: "Bugs", tools: tools, subtitle: fmt.Sprintf("%d bug files, newest first.", len(result.Rows)), body: []ui.Component{
		built.Filter, ui.Region{ID: "bugs", Body: []ui.Component{ui.Card{Flush: ui.Edge{}, Body: []ui.Component{built.Table}}}}, unreadableNote("bugs", len(result.Unreadable)),
	}})
}

func (s *Server) bug(w http.ResponseWriter, r *http.Request) {
	result, err := s.config.ReadBugs()
	if err != nil {
		s.problem(w, r, "bugs", "Bugs", err)
		return
	}
	index := slices.IndexFunc(result.Rows, func(b source.Bug) bool { return b.Path == r.PathValue("path") })
	if index < 0 {
		s.notFound(w, r)
		return
	}
	bug := result.Rows[index]
	text, err := s.config.BugText(bug)
	if err != nil {
		s.problem(w, r, "bugs", bug.Title, err)
		return
	}
	tools := []ui.Component{}
	for _, pull := range bug.PullLinks {
		tools = append(tools, ui.LinkButton{Link: ui.Link{Label: "Fix PR", Href: pull, Icon: ui.IconGitPullRequest}, Style: ui.Secondary{}})
	}
	facts := ui.Cluster{Items: []ui.Component{ui.Pill{Text: bug.Key}, statusTag(bug.Status), severityTag(bug.Severity), ui.Pill{Text: bug.Folder}}}
	if bug.Repo != "" {
		facts.Items = append(facts.Items, ui.Pill{Text: bug.Repo})
	}
	tools = append(tools, ui.HandToAgent{Label: "Hand to agent", Prompt: s.bugPrompt(bug)})
	s.page(w, r, frame{key: "bugs", title: bug.Title, subtitle: "Found " + dateText(bug.Found), tools: tools, body: []ui.Component{
		ui.Card{Body: []ui.Component{facts}},
		viewer(bug.Title, bug.Path, source.Markdown{}, text, "", headingsOf(bug)),
		ui.Card{Title: "Draft a mission from this bug", Body: []ui.Component{s.draftForm(bug), ui.Notes{Text: "The draft is written to the missions folder on this laptop. Base lists it with its check result."}}},
	}})
}

func statusTag(status source.Status) ui.Component {
	name := board.StatusName(status)
	switch status.(type) {
	case source.StatusOpen:
		return ui.Tag{Text: name, Tone: ui.Red{}}
	case source.StatusInProgress:
		return ui.Tag{Text: name, Tone: ui.Amber{}}
	case source.StatusFixed:
		return ui.Tag{Text: name, Tone: ui.Violet{}}
	case source.StatusDeployed:
		return ui.Tag{Text: name, Tone: ui.Green{}}
	case source.StatusNotABug:
		return ui.Tag{Text: name, Tone: ui.Neutral{}}
	case source.StatusUnknown:
		return ui.Blank{Label: "status not set"}
	}
	return ui.Tag{Text: name, Tone: ui.Neutral{}}
}

func severityTag(severity source.Severity) ui.Component {
	name := board.SeverityName(severity)
	switch severity.(type) {
	case source.SeverityHigh:
		return ui.Tag{Text: name, Tone: ui.Red{}}
	case source.SeverityMedium:
		return ui.Tag{Text: name, Tone: ui.Amber{}}
	case source.SeverityLow:
		return ui.Tag{Text: name, Tone: ui.Neutral{}}
	case source.SeverityUnknown:
		return ui.Blank{Label: "severity not set"}
	}
	return ui.Tag{Text: name, Tone: ui.Neutral{}}
}

func unreadableNote(source string, count int) ui.Component {
	if count == 0 {
		return ui.Cluster{}
	}
	return ui.Card{Title: "Data quality", Action: ui.WithLink{Link: ui.Link{Label: "Open", Href: "/quality"}}, Body: []ui.Component{
		ui.Notes{Icon: ui.IconWarning, Text: fmt.Sprintf("%d %s files could not be read.", count, source)},
	}}
}

func bugIDCell(b source.Bug) ui.Component {
	if board.IsBugID(b.Key) {
		return ui.Mono{Text: b.Key}
	}
	return ui.Blank{Label: "no bug ID"}
}
