package ui_test

import (
	"strings"
	"testing"

	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
)

func TestAreaSeriesGeometry(t *testing.T) {
	view := ui.AreaSeries{Label: "minutes", Points: []ui.Point{{Label: "a", Value: 0}, {Label: "b", Value: 50}, {Label: "c", Value: 100}}, Now: ui.NowAt{Index: 1}}.View()
	if view.Line != "M6 134 L160 70 L314 6" {
		t.Errorf("line: %q", view.Line)
	}
	if view.Area != "M6 134 L160 70 L314 6 L314 134 L6 134 Z" || view.NowX != "160" || !view.HasNow || view.MaxLabel != "100" {
		t.Errorf("view: %+v", view)
	}
	one := ui.AreaSeries{Points: []ui.Point{{Label: "only", Value: 4}}}.View()
	if one.Empty || one.Line != "M6 31.6 L314 31.6" {
		t.Errorf("one point draws a flat line: %+v", one)
	}
	if !(ui.AreaSeries{}).View().Empty {
		t.Error("no points must be empty")
	}
	outOfRange := ui.AreaSeries{Points: []ui.Point{{Value: 1}}, Now: ui.NowAt{Index: 7}}.View()
	if outOfRange.HasNow {
		t.Error("a now marker past the end is dropped")
	}
}

func TestStackedBarsGeometry(t *testing.T) {
	view := ui.StackedBars{Series: []ui.BarSeries{{Tone: ui.ChartViolet{}}, {Tone: ui.ChartPink{}}}, Bars: []ui.Bar{{Label: "a", Values: []float64{3, 2}}, {Label: "b", Values: []float64{0, 0}}}, Highlight: ui.NowAt{Index: 0}}.View()
	if view.Max != "5" || len(view.Columns) != 2 || len(view.Columns[0].Segments) != 2 || len(view.Columns[1].Segments) != 0 || !view.Columns[0].Highlight {
		t.Fatalf("view: %+v", view)
	}
	first := view.Columns[0].Segments
	if first[0].Height != "76.8" || first[0].Y != "57.2" || first[1].Y != "6" || first[1].Class != "bar-pink" {
		t.Errorf("segments: %+v", first)
	}
	if !(ui.StackedBars{}).View().Empty {
		t.Error("no bars must be empty")
	}
}

func TestDonutAndGauge(t *testing.T) {
	donut := ui.Donut{Slices: []ui.Slice{{Label: "won", Value: 3, Tone: ui.ChartViolet{}}, {Label: "stuck", Value: 1, Tone: ui.ChartPink{}}, {Label: "none", Value: 0, Tone: ui.ChartGrey{}}}}.View()
	if donut.Total != "4" || len(donut.Arcs) != 2 || donut.Arcs[0].Percent != "75" || donut.Arcs[1].Percent != "25" {
		t.Errorf("donut: %+v", donut)
	}
	whole := ui.Donut{Slices: []ui.Slice{{Value: 1, Tone: ui.ChartViolet{}}}}.View()
	if strings.Count(whole.Arcs[0].Path, "Z") != 2 {
		t.Errorf("a single slice is a full ring: %q", whole.Arcs[0].Path)
	}
	if !(ui.Donut{}).View().Empty || !(ui.Gauge{Value: 3}).View().Empty {
		t.Error("no data must be empty")
	}
	for value, want := range map[float64]string{-1: "0", 2: "50", 9: "100"} {
		if got := (ui.Gauge{Value: value, Max: 4}).View().Percent; got != want {
			t.Errorf("gauge %v of 4: got %s, want %s", value, got, want)
		}
	}
}

func TestEveryChartHasADataTable(t *testing.T) {
	renderer := mustRenderer(t)
	points := []ui.Point{{Label: "22:00", Value: 3}}
	for name, chart := range map[string]ui.Component{
		"area":  ui.AreaSeries{Label: "Player minutes", Points: points},
		"trend": ui.TrendLine{Label: "Lives lost", Points: points},
		"bars":  ui.StackedBars{Label: "Clears", Series: []ui.BarSeries{{Label: "Won", Tone: ui.ChartViolet{}}}, Bars: []ui.Bar{{Label: "Mon", Values: []float64{2}}}},
	} {
		html := render(t, renderer, chart)
		if !strings.Contains(html, `<table class="sr">`) || !strings.Contains(html, `role="img"`) {
			t.Errorf("%s: needs an image role and a hidden data table:\n%s", name, html)
		}
	}
	donut := render(t, renderer, ui.Donut{Label: "Outcomes", Slices: []ui.Slice{{Label: "Won", Value: 2, Tone: ui.ChartViolet{}}}})
	if !strings.Contains(donut, "Won") || !strings.Contains(donut, "2 · 100%") {
		t.Errorf("donut lists its values as text:\n%s", donut)
	}
}

func TestSmallComponentsRenderTheirValues(t *testing.T) {
	renderer := mustRenderer(t)
	hearts := render(t, renderer, ui.Hearts{Left: 1, Total: 3})
	if strings.Count(hearts, `class="full"`) != 1 || strings.Count(hearts, `class="empty-h"`) != 2 || !strings.Contains(hearts, "1 of 3 lives left") {
		t.Errorf("hearts:\n%s", hearts)
	}
	progress := render(t, renderer, ui.Progress{Value: 1, Max: 4, Tone: ui.Behind{}, Label: "1 of 4"})
	if !strings.Contains(progress, `class="fill" width="27.5"`) || !strings.Contains(progress, `prog bad`) {
		t.Errorf("progress:\n%s", progress)
	}
	if got := (ui.AreaSeries{Points: []ui.Point{{Value: 2.3}}}).View().MaxLabel; got != "2.5" {
		t.Errorf("axis top for 2.3: got %s, want 2.5", got)
	}
	table := render(t, renderer, ui.Table{Caption: "t", Columns: []ui.Column{
		{Label: "Name", Align: ui.Left{}, Sort: ui.NotSortable{}, Mobile: ui.Always{}},
		{Label: "Due", Align: ui.Right{}, Sort: ui.Sortable{Href: "/m?sort=due", State: ui.SortedUp{}}, Mobile: ui.WideOnly{}},
	}, Rows: []ui.Row{{Href: "/m/1", Cells: []ui.Component{ui.Text{Strong: "one"}, ui.Mono{Text: "Mon"}}}}, Pager: ui.Pager{Total: 1, First: 1, Last: 1, Prev: ui.NoLink{}, Next: ui.NoLink{}}})
	for _, want := range []string{`<td class="r hide-s">`, `aria-sort="ascending"`, `<a class="row-link" href="/m/1">`, `data-href="/m/1"`} {
		if !strings.Contains(table, want) {
			t.Errorf("table lacks %q:\n%s", want, table)
		}
	}
}
