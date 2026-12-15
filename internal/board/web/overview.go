package web

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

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
		case "queued", "playing", "waiting_ci", "checkpoint", "resting":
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
