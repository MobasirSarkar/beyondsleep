package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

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

func rangeButton(label, href string, current bool) ui.LinkButton {
	if current {
		return ui.LinkButton{Link: ui.Link{Label: label, Href: href}, Style: ui.Primary{}}
	}
	return ui.LinkButton{Link: ui.Link{Label: label, Href: href}, Style: ui.Secondary{}}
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
