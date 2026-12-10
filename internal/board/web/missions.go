package web

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

var stages = []struct{ label, state string }{{"Queued", "queued"}, {"Playing", "playing"}, {"CI", "waiting_ci"}, {"Checkpoint", "checkpoint"}, {"Won", "won"}}

func (s *Server) clockOf(snapshot status.Snapshot) clockView {
	zone, err := time.LoadLocation(snapshot.Zone)
	if err != nil || snapshot.Zone == "" {
		zone = time.Local
	}
	return clockView{now: s.clock(), zone: zone}
}

func (c clockView) stamp(raw string) string {
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return "—"
	}
	local := at.In(c.zone)
	if local.Format(time.DateOnly) == c.now.In(c.zone).Format(time.DateOnly) {
		return local.Format("15:04")
	}
	return local.Format("Mon 2 Jan 15:04")
}

func (s *Server) missionList() list[status.Mission] {
	return list[status.Mission]{
		entity: board.Missions, path: "/missions", search: "Search missions",
		href:  func(m status.Mission) string { return "/missions/" + m.ID },
		empty: ui.EmptyState{Icon: ui.IconCrosshair, Title: "No missions match", Text: "Clear a filter, or queue a mission on the Arena with beyond start.", Action: ui.WithLink{Link: ui.Link{Label: "Clear filters", Href: "/missions"}}},
	}
}

func (s *Server) missionColumns(c clockView) []column[status.Mission] {
	return []column[status.Mission]{
		{label: "Mission", sort: "title", align: ui.Left{}, mobile: ui.Always{}, cell: func(m status.Mission) ui.Component {
			return ui.Text{Strong: m.Title, Sub: m.Slug + " · " + m.Repo}
		}},
		{label: "State", sort: "state", align: ui.Left{}, mobile: ui.Always{}, cell: func(m status.Mission) ui.Component { return stateTag(m.State) }},
		{label: "Lives", sort: "lives_left", align: ui.Left{}, mobile: ui.WideOnly{}, cell: func(m status.Mission) ui.Component {
			return ui.Hearts{Left: int(m.LivesLeft), Total: int(m.LivesStart)}
		}},
		{label: "Player", sort: "player", align: ui.Left{}, mobile: ui.WideOnly{}, cell: func(m status.Mission) ui.Component { return ui.Mono{Text: board.PlayerName(m.Run)} }},
		{label: "Deadline", sort: "deadline", align: ui.Right{}, mobile: ui.WideOnly{}, cell: func(m status.Mission) ui.Component { return ui.Mono{Text: c.stamp(m.Deadline)} }},
	}
}

func (s *Server) missions(w http.ResponseWriter, r *http.Request) {
	view := s.feed.View()
	c := s.clockOf(view.Snapshot)
	spec := s.missionList()
	spec.columns = s.missionColumns(c)
	built, err := spec.build(view.Snapshot.Missions, r.URL.Query())
	if err != nil {
		s.problem(w, r, "missions", "Missions", err)
		return
	}
	s.page(w, r, frame{key: "missions", title: "Missions", tools: []ui.Component{s.exportMenu("missions", r)}, subtitle: fmt.Sprintf("%d missions on %s, newest first.", len(view.Snapshot.Missions), view.Host), body: []ui.Component{
		built.Filter, ui.Region{ID: "missions", Body: []ui.Component{ui.Card{Flush: ui.Edge{}, Body: []ui.Component{built.Table}}}},
	}})
}

func (s *Server) mission(w http.ResponseWriter, r *http.Request) {
	view := s.feed.View()
	index := slices.IndexFunc(view.Snapshot.Missions, func(m status.Mission) bool { return m.ID == r.PathValue("id") })
	if index < 0 {
		s.notFound(w, r)
		return
	}
	m := view.Snapshot.Missions[index]
	c := s.clockOf(view.Snapshot)
	events := eventsOf(view.Snapshot.Events, m.ID)
	var tools []ui.Component
	if m.State.PRURL != "" {
		tools = append(tools, ui.LinkButton{Link: ui.Link{Label: fmt.Sprintf("Open PR #%d", m.State.PR), Href: m.State.PRURL, Icon: ui.IconGitPullRequest}, Style: ui.Primary{}})
	}
	facts := []ui.Component{
		ui.Cluster{Items: []ui.Component{stateTag(m.State), ui.Hearts{Left: int(m.LivesLeft), Total: int(m.LivesStart)}, ui.Pill{Text: m.Repo}, ui.Pill{Text: board.PlayerName(m.Run)}}},
		stepBar(m, events),
		ui.Notes{Text: "Deadline " + c.stamp(m.Deadline) + stateNote(m.State)},
	}
	if len(m.Bosses) > 0 {
		bosses := []ui.Component{}
		for _, boss := range m.Bosses {
			bosses = append(bosses, ui.Tag{Text: "Boss level: " + boss, Tone: ui.Violet{}})
		}
		facts = append(facts, ui.Cluster{Items: bosses})
	}
	if m.BugReport != "" {
		facts = append(facts, ui.Notes{Icon: ui.IconBug, Text: "The player said: " + m.BugReport})
	}
	tools = append(tools, s.reportTools("Mission report", "mission", url.Values{"id": {m.ID}})...)
	s.page(w, r, frame{key: "missions", title: m.Title, subtitle: m.Slug + " · " + m.ID, tools: tools, body: []ui.Component{
		ui.Grid{Columns: ui.MainAndSide{}, Items: []ui.Component{
			ui.Region{ID: "mission-" + m.ID, Body: []ui.Component{
				ui.Card{Title: "Status", Body: facts},
				ui.Card{Title: "Walkthrough", Count: fmt.Sprint(len(events)), Body: []ui.Component{walkthrough(events, c)}},
			}},
			ui.Card{Title: "Done when", Body: []ui.Component{goals(m, events)}},
		}},
	}})
}

func (s *Server) needs(w http.ResponseWriter, r *http.Request) {
	view := s.feed.View()
	needs := board.Needs(view.Snapshot.Missions, view.Snapshot.Events)
	cards := []ui.Component{}
	for _, need := range needs {
		cards = append(cards, needCard(need, s.clock(), s.feed.View().Host))
	}
	body := ui.Component(ui.Grid{Columns: ui.Three{}, Items: cards})
	if len(cards) == 0 {
		body = ui.Card{Body: []ui.Component{ui.EmptyState{Icon: ui.IconCheckCircle, Title: "Nothing needs you", Text: "Stuck missions, bug reports and missions out of lives show here.", Action: ui.NoLink{}}}}
	}
	s.page(w, r, frame{key: "needs", title: "Needs you", subtitle: fmt.Sprintf("%d missions wait for you, newest first.", len(needs)), body: []ui.Component{ui.Region{ID: "needs", Body: []ui.Component{body}}}})
}
