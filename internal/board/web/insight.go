package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

const repoTimeout = 15 * time.Second

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	view := s.feed.View()
	snapshot := view.Snapshot
	c := s.clockOf(snapshot)
	needs := board.Needs(snapshot.Missions, snapshot.Events)
	tonight := lastNight(snapshot.Series.Nights)
	week := snapshot.Series.Nights[max(0, len(snapshot.Series.Nights)-7):]
	stats := ui.Grid{Columns: ui.Four{}, Items: []ui.Component{
		ui.StatCard{Label: "Clears tonight", Value: strconv.Itoa(tonight.Clears), Foot: fmt.Sprintf("%d stuck, %d out of lives", tonight.Stuck, tonight.Failed), Tone: ui.Violet{}, Link: ui.WithLink{Link: ui.Link{Href: "/missions?state=won"}}},
		ui.StatCard{Label: "Needs you", Value: strconv.Itoa(len(needs)), Foot: oldestNeed(needs, c.now), Tone: ui.Pink{}, Link: ui.WithLink{Link: ui.Link{Href: "/needs"}}},
		ui.StatCard{Label: "Lives lost tonight", Value: strconv.FormatInt(tonight.LivesLost, 10), Foot: fmt.Sprintf("%d this week", livesLost(week)), Tone: ui.Sage{}, Link: ui.WithLink{Link: ui.Link{Href: "/history"}}},
		ui.StatCard{Label: "Player time tonight", Value: strconv.FormatFloat(playerHours(snapshot.Series.Hours, tonight), 'f', 1, 64), Unit: "h", Foot: fmt.Sprintf("%d still going", len(active(snapshot.Missions))), Tone: ui.Neutral{}, Link: ui.WithLink{Link: ui.Link{Href: "/missions?state=playing&state=waiting_ci&state=checkpoint&state=queued"}}},
	}}
	clears, total := 0, 0
	for _, night := range week {
		clears += night.Clears
		total += night.Clears + night.Stuck + night.Failed
	}
	charts := ui.Grid{Columns: ui.Three{}, Items: []ui.Component{
		ui.ChartCard{Label: "Clear rate this week", Chart: ui.Gauge{Label: "Clear rate this week", Value: float64(clears), Max: float64(total), Caption: fmt.Sprintf("%d of %d missions won", clears, total)}},
		ui.ChartCard{Label: "Player time", Value: "last 24 h", Chart: hoursChart(snapshot.Series.Hours, c)},
		ui.ChartCard{Label: "Clears this week", Legend: outcomeLegend(), Chart: nightsChart(week, c)},
	}}
	cards := []ui.Component{}
	for _, need := range needs[:min(3, len(needs))] {
		cards = append(cards, needCard(need, c.now, view.Host))
	}
	needsBody := ui.Component(ui.Grid{Columns: ui.Three{}, Items: cards})
	if len(cards) == 0 {
		needsBody = ui.Card{Body: []ui.Component{ui.EmptyState{Icon: ui.IconCheckCircle, Title: "Nothing needs you", Action: ui.NoLink{}}}}
	}
	going := s.missionTable(active(snapshot.Missions), c, "Nothing is playing", "/missions?state=playing&state=waiting_ci&state=checkpoint&state=queued")
	won := s.missionTable(byState(snapshot.Missions, "won"), c, "No wins yet", "/missions?state=won")
	s.page(w, r, frame{key: "overview", title: "Overview", tools: s.reportTools("Night report", "night", url.Values{}), subtitle: "Morning check: what won, what needs you, what is still going.", body: []ui.Component{
		ui.Region{ID: "stats", Body: []ui.Component{stats}},
		ui.Region{ID: "charts", Body: []ui.Component{charts}},
		ui.Card{Title: "Needs you", Count: strconv.Itoa(len(needs)), Action: ui.WithLink{Link: ui.Link{Label: "See all", Href: "/needs"}}, Body: []ui.Component{ui.Region{ID: "overview-needs", Body: []ui.Component{needsBody}}}},
		ui.Grid{Columns: ui.Two{}, Items: []ui.Component{
			ui.Card{Title: "Still going", Flush: ui.Edge{}, Action: ui.WithLink{Link: ui.Link{Label: "All", Href: "/missions"}}, Body: []ui.Component{ui.Region{ID: "going", Body: []ui.Component{going}}}},
			ui.Card{Title: "Latest wins", Flush: ui.Edge{}, Action: ui.WithLink{Link: ui.Link{Label: "All", Href: "/missions?state=won"}}, Body: []ui.Component{ui.Region{ID: "wins", Body: []ui.Component{won}}}},
		}},
	}})
}

func (s *Server) missionTable(missions []status.Mission, c clockView, empty, more string) ui.Table {
	slices.SortFunc(missions, func(a, b status.Mission) int { return strings.Compare(b.ID, a.ID) })
	table := ui.Table{Caption: "Missions", Empty: ui.EmptyState{Icon: ui.IconCrosshair, Title: empty, Action: ui.NoLink{}}, Pager: ui.Pager{Prev: ui.NoLink{}, Next: ui.NoLink{}}}
	columns := s.missionColumns(c)
	for _, col := range columns {
		table.Columns = append(table.Columns, ui.Column{Label: col.label, Align: col.align, Sort: ui.NotSortable{}, Mobile: col.mobile})
	}
	for _, m := range missions[:min(8, len(missions))] {
		cells := []ui.Component{}
		for _, col := range columns {
			cells = append(cells, col.cell(m))
		}
		table.Rows = append(table.Rows, ui.Row{Href: "/missions/" + m.ID, Cells: cells})
	}
	if len(missions) > 8 {
		table.Pager = ui.Pager{First: 1, Last: 8, Total: len(missions), Prev: ui.NoLink{}, Next: ui.WithLink{Link: ui.Link{Label: "All", Href: more}}}
	}
	return table
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	view := s.feed.View()
	snapshot := view.Snapshot
	c := s.clockOf(snapshot)
	span := 7
	if r.URL.Query().Get("nights") == "14" {
		span = 14
	}
	nights := snapshot.Series.Nights[max(0, len(snapshot.Series.Nights)-span):]
	clears, stuck, failed := 0, 0, 0
	for _, night := range nights {
		clears, stuck, failed = clears+night.Clears, stuck+night.Stuck, failed+night.Failed
	}
	pills := ui.Cluster{Items: []ui.Component{rangeButton("7 nights", "/history", span == 7), rangeButton("14 nights", "/history?nights=14", span == 14)}}
	s.page(w, r, frame{key: "history", title: "History", subtitle: fmt.Sprintf("Won against stuck, night by night, in %s.", c.zone), tools: append([]ui.Component{pills}, s.reportTools("Week report", "week", url.Values{})...), body: []ui.Component{
		ui.Region{ID: "history-stats", Body: []ui.Component{ui.Grid{Columns: ui.Four{}, Items: []ui.Component{
			ui.StatCard{Label: "Wins", Value: strconv.Itoa(clears), Foot: fmt.Sprintf("last %d nights", span), Tone: ui.Violet{}},
			ui.StatCard{Label: "Stuck", Value: strconv.Itoa(stuck), Foot: fmt.Sprintf("last %d nights", span), Tone: ui.Pink{}},
			ui.StatCard{Label: "Out of lives", Value: strconv.Itoa(failed), Foot: fmt.Sprintf("last %d nights", span), Tone: ui.Neutral{}},
			ui.StatCard{Label: "Lives lost", Value: strconv.FormatInt(livesLost(nights), 10), Foot: fmt.Sprintf("last %d nights", span), Tone: ui.Sage{}},
		}}}},
		ui.Region{ID: "history-charts", Body: []ui.Component{ui.Grid{Columns: ui.WideAndSide{}, Items: []ui.Component{
			ui.ChartCard{Label: "Outcomes per night", Legend: outcomeLegend(), Chart: nightsChart(nights, c)},
			ui.ChartCard{Label: "Outcomes", Chart: ui.Donut{Label: "Outcomes", Slices: []ui.Slice{{Label: "Won", Value: float64(clears), Tone: ui.ChartViolet{}}, {Label: "Stuck", Value: float64(stuck), Tone: ui.ChartPink{}}, {Label: "Out of lives", Value: float64(failed), Tone: ui.ChartGrey{}}}}},
		}}}},
		ui.Card{Title: "Toughest stages", Flush: ui.Edge{}, Body: []ui.Component{ui.Region{ID: "toughest", Body: []ui.Component{toughest(snapshot.Events, nights)}}}},
	}})
}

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

func rangeButton(label, href string, current bool) ui.LinkButton {
	if current {
		return ui.LinkButton{Link: ui.Link{Label: label, Href: href}, Style: ui.Primary{}}
	}
	return ui.LinkButton{Link: ui.Link{Label: label, Href: href}, Style: ui.Secondary{}}
}

type stageTally struct {
	stage    string
	lives    int64
	failures int
}

func toughestStages(events []status.Event, nights []status.Night) []stageTally {
	since := time.Time{}
	if len(nights) > 0 {
		since, _ = time.Parse(time.RFC3339, nights[0].Starts)
	}
	lastLives := map[string]int64{}
	byStage := map[string]*stageTally{}
	ordered := slices.Clone(events)
	slices.SortFunc(ordered, func(a, b status.Event) int { return strings.Compare(a.ID, b.ID) })
	for _, event := range ordered {
		at, err := time.Parse(time.RFC3339, event.At)
		lost := int64(0)
		if event.LivesLeft != nil {
			if before, seen := lastLives[event.Mission]; seen && *event.LivesLeft < before {
				lost = before - *event.LivesLeft
			}
			lastLives[event.Mission] = *event.LivesLeft
		}
		failure := event.Cause.Kind == "ci_red" || event.Cause.Kind == "checkpoint_failed" || event.To.Name == "stuck"
		if err != nil || at.Before(since) || (lost == 0 && !failure) {
			continue
		}
		entry, found := byStage[event.From]
		if !found {
			entry = &stageTally{stage: event.From}
			byStage[event.From] = entry
		}
		entry.lives += lost
		if failure {
			entry.failures++
		}
	}
	tallies := []stageTally{}
	for _, entry := range byStage {
		tallies = append(tallies, *entry)
	}
	slices.SortFunc(tallies, func(a, b stageTally) int {
		return cmp.Or(cmp.Compare(b.lives, a.lives), cmp.Compare(b.failures, a.failures), strings.Compare(a.stage, b.stage))
	})
	return tallies
}

func toughest(events []status.Event, nights []status.Night) ui.Component {
	table := ui.Table{Caption: "Toughest stages", Pager: ui.Pager{Prev: ui.NoLink{}, Next: ui.NoLink{}}, Empty: ui.EmptyState{Icon: ui.IconTrophy, Title: "No lives lost in this range", Action: ui.NoLink{}}, Columns: []ui.Column{
		{Label: "Stage", Align: ui.Left{}, Sort: ui.NotSortable{}, Mobile: ui.Always{}},
		{Label: "Lives lost", Align: ui.Right{}, Sort: ui.NotSortable{}, Mobile: ui.Always{}},
		{Label: "Setbacks", Align: ui.Right{}, Sort: ui.NotSortable{}, Mobile: ui.Always{}},
	}}
	for _, entry := range toughestStages(events, nights) {
		table.Rows = append(table.Rows, ui.Row{Cells: []ui.Component{stateTag(status.State{Name: entry.stage}), ui.Mono{Text: strconv.FormatInt(entry.lives, 10)}, ui.Mono{Text: strconv.Itoa(entry.failures)}}})
	}
	return table
}

func hoursChart(hours []status.Hour, c clockView) ui.AreaSeries {
	recent := hours[max(0, len(hours)-24):]
	series := ui.AreaSeries{Label: "Player minutes per hour", Unit: "min", Now: ui.NoNow{}}
	for index, hour := range recent {
		at, err := time.Parse(time.RFC3339, hour.Starts)
		label := "—"
		if err == nil {
			label = at.In(c.zone).Format("15:04")
			if !c.now.Before(at) && c.now.Before(at.Add(time.Hour)) {
				series.Now = ui.NowAt{Index: index}
			}
		}
		series.Points = append(series.Points, ui.Point{Label: label, Value: math.Round(hour.PlayerMinutes*10) / 10})
	}
	return series
}

func nightsChart(nights []status.Night, c clockView) ui.StackedBars {
	bars := ui.StackedBars{Label: "Outcomes per night", Series: []ui.BarSeries{{Label: "Won", Tone: ui.ChartViolet{}}, {Label: "Stuck", Tone: ui.ChartPink{}}, {Label: "Out of lives", Tone: ui.ChartGrey{}}}, Highlight: ui.NoNow{}}
	for index, night := range nights {
		at, err := time.Parse(time.RFC3339, night.Starts)
		label := "—"
		if err == nil {
			label = at.In(c.zone).Format("2 Jan")
		}
		bars.Bars = append(bars.Bars, ui.Bar{Label: label, Values: []float64{float64(night.Clears), float64(night.Stuck), float64(night.Failed)}})
		if index == len(nights)-1 {
			bars.Highlight = ui.NowAt{Index: index}
		}
	}
	return bars
}

func outcomeLegend() []ui.LegendItem {
	return []ui.LegendItem{{Label: "Won", Tone: ui.ChartViolet{}}, {Label: "Stuck", Tone: ui.ChartPink{}}, {Label: "Out of lives", Tone: ui.ChartGrey{}}}
}

func lastNight(nights []status.Night) status.Night {
	if len(nights) == 0 {
		return status.Night{}
	}
	return nights[len(nights)-1]
}

func livesLost(nights []status.Night) int64 {
	total := int64(0)
	for _, night := range nights {
		total += night.LivesLost
	}
	return total
}

func playerHours(hours []status.Hour, tonight status.Night) float64 {
	starts, err := time.Parse(time.RFC3339, tonight.Starts)
	if err != nil {
		return 0
	}
	minutes := 0.0
	for _, hour := range hours {
		if at, err := time.Parse(time.RFC3339, hour.Starts); err == nil && !at.Before(starts) {
			minutes += hour.PlayerMinutes
		}
	}
	return math.Round(minutes/6) / 10
}

func oldestNeed(needs []board.Need, now time.Time) string {
	if len(needs) == 0 {
		return "all clear"
	}
	return "oldest " + ago(now, needs[len(needs)-1].Since)
}

func active(missions []status.Mission) []status.Mission {
	var going []status.Mission
	for _, m := range missions {
		switch m.State.Name {
		case "queued", "playing", "waiting_ci", "checkpoint":
			going = append(going, m)
		}
	}
	return going
}

func byState(missions []status.Mission, name string) []status.Mission {
	var matched []status.Mission
	for _, m := range missions {
		if m.State.Name == name {
			matched = append(matched, m)
		}
	}
	return matched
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
