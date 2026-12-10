package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type Point struct {
	Label string
	Value float64
}

type ChartCard struct {
	Label  string
	Value  string
	Chart  Component
	Legend []LegendItem
}

type LegendItem struct {
	Label string
	Tone  ChartTone
}

//sumtype:decl
type ChartTone interface{ chartClass() string }

type ChartViolet struct{}

type ChartPink struct{}

type ChartSage struct{}

type ChartGrey struct{}

func (ChartViolet) chartClass() string { return "violet" }
func (ChartPink) chartClass() string   { return "pink" }
func (ChartSage) chartClass() string   { return "sage" }
func (ChartGrey) chartClass() string   { return "grey" }

type Gauge struct {
	Label   string
	Value   float64
	Max     float64
	Caption string
}

type AreaSeries struct {
	Label  string
	Unit   string
	Points []Point
	Now    NowMarker
}

//sumtype:decl
type NowMarker interface{ isNowMarker() }

type NowAt struct{ Index int }

type NoNow struct{}

func (NowAt) isNowMarker() {}
func (NoNow) isNowMarker() {}

type StackedBars struct {
	Label     string
	Series    []BarSeries
	Bars      []Bar
	Highlight NowMarker
}

type BarSeries struct {
	Label string
	Tone  ChartTone
}

type Bar struct {
	Label  string
	Values []float64
}

type Donut struct {
	Label  string
	Slices []Slice
}

type Slice struct {
	Label string
	Value float64
	Tone  ChartTone
}

type TrendLine struct {
	Label  string
	Unit   string
	Points []Point
}

const (
	chartWidth  = 320.0
	chartHeight = 140.0
	chartPad    = 6.0
)

type gaugeView struct {
	Track, Fill string
	Percent     string
	Empty       bool
}

func (g Gauge) View() gaugeView {
	if g.Max <= 0 {
		return gaugeView{Empty: true}
	}
	fraction := math.Max(0, math.Min(1, g.Value/g.Max))
	return gaugeView{
		Track:   arc(160, 150, 120, math.Pi, 2*math.Pi),
		Fill:    arc(160, 150, 120, math.Pi, math.Pi+math.Pi*fraction),
		Percent: strconv.Itoa(int(math.Round(fraction * 100))),
	}
}

type lineView struct {
	Line, Area  string
	NowX, NowY  string
	HasNow      bool
	Empty       bool
	Gridlines   []string
	First, Last string
	MaxLabel    string
}

func (a AreaSeries) View() lineView {
	return lineGeometry(a.Points, a.Now, true)
}

func (t TrendLine) View() lineView {
	return lineGeometry(t.Points, NoNow{}, false)
}

func lineGeometry(points []Point, now NowMarker, filled bool) lineView {
	if len(points) == 0 {
		return lineView{Empty: true}
	}
	top := 0.0
	for _, point := range points {
		top = math.Max(top, point.Value)
	}
	top = niceCeil(top)
	xs := make([]float64, len(points))
	ys := make([]float64, len(points))
	for index, point := range points {
		xs[index] = chartPad
		if len(points) > 1 {
			xs[index] = chartPad + float64(index)*(chartWidth-2*chartPad)/float64(len(points)-1)
		}
		ys[index] = chartHeight - chartPad - (math.Max(0, point.Value)/top)*(chartHeight-2*chartPad)
	}
	var line strings.Builder
	for index := range points {
		command := "L"
		if index == 0 {
			command = "M"
		}
		fmt.Fprintf(&line, "%s%s %s ", command, num(xs[index]), num(ys[index]))
	}
	if len(points) == 1 {
		fmt.Fprintf(&line, "L%s %s", num(chartWidth-chartPad), num(ys[0]))
		xs = append(xs, chartWidth-chartPad)
	}
	view := lineView{Line: strings.TrimSpace(line.String()), First: points[0].Label, Last: points[len(points)-1].Label, MaxLabel: trimFloat(top)}
	if filled {
		view.Area = fmt.Sprintf("%s L%s %s L%s %s Z", view.Line, num(xs[len(xs)-1]), num(chartHeight-chartPad), num(xs[0]), num(chartHeight-chartPad))
	}
	for _, fraction := range []float64{0.25, 0.5, 0.75} {
		view.Gridlines = append(view.Gridlines, num(chartPad+fraction*(chartHeight-2*chartPad)))
	}
	if at, isAt := now.(NowAt); isAt && at.Index >= 0 && at.Index < len(points) {
		view.HasNow, view.NowX, view.NowY = true, num(xs[at.Index]), num(ys[at.Index])
	}
	return view
}

type barsView struct {
	Columns []barColumn
	Empty   bool
	Width   string
	Max     string
}

type barColumn struct {
	Label     string
	X         string
	Segments  []barSegment
	Highlight bool
	Total     string
}

type barSegment struct {
	Y, Height string
	Class     string
}

func (s StackedBars) View() barsView {
	if len(s.Bars) == 0 {
		return barsView{Empty: true}
	}
	top := 0.0
	for _, bar := range s.Bars {
		total := 0.0
		for _, value := range bar.Values {
			total += math.Max(0, value)
		}
		top = math.Max(top, total)
	}
	top = niceCeil(top)
	slot := (chartWidth - 2*chartPad) / float64(len(s.Bars))
	width := math.Max(2, math.Min(28, slot*0.62))
	highlight := -1
	if at, isAt := s.Highlight.(NowAt); isAt {
		highlight = at.Index
	}
	view := barsView{Width: num(width), Max: trimFloat(top)}
	for index, bar := range s.Bars {
		column := barColumn{Label: bar.Label, X: num(chartPad + slot*float64(index) + (slot-width)/2), Highlight: index == highlight}
		base := chartHeight - chartPad
		total := 0.0
		for series, value := range bar.Values {
			if value <= 0 || series >= len(s.Series) {
				continue
			}
			height := value / top * (chartHeight - 2*chartPad)
			base -= height
			total += value
			column.Segments = append(column.Segments, barSegment{Y: num(base), Height: num(height), Class: "bar-" + s.Series[series].Tone.chartClass()})
		}
		column.Total = trimFloat(total)
		view.Columns = append(view.Columns, column)
	}
	return view
}

type donutView struct {
	Arcs  []donutArc
	Total string
	Empty bool
}

type donutArc struct {
	Path    string
	Class   string
	Label   string
	Value   string
	Percent string
}

func (d Donut) View() donutView {
	total := 0.0
	for _, slice := range d.Slices {
		total += math.Max(0, slice.Value)
	}
	if total == 0 {
		return donutView{Empty: true}
	}
	view := donutView{Total: trimFloat(total)}
	start := -math.Pi / 2
	for _, slice := range d.Slices {
		if slice.Value <= 0 {
			continue
		}
		sweep := slice.Value / total * 2 * math.Pi
		path := ring(100, 100, 90, 58, start, start+sweep)
		view.Arcs = append(view.Arcs, donutArc{
			Path: path, Class: "slice-" + slice.Tone.chartClass(), Label: slice.Label, Value: trimFloat(slice.Value),
			Percent: strconv.Itoa(int(math.Round(slice.Value / total * 100))),
		})
		start += sweep
	}
	return view
}

func arc(cx, cy, r, from, to float64) string {
	large := 0
	if to-from > math.Pi {
		large = 1
	}
	return fmt.Sprintf("M%s %s A%s %s 0 %d 1 %s %s",
		num(cx+r*math.Cos(from)), num(cy+r*math.Sin(from)), num(r), num(r), large, num(cx+r*math.Cos(to)), num(cy+r*math.Sin(to)))
}

func ring(cx, cy, outer, inner, from, to float64) string {
	if to-from >= 2*math.Pi-1e-9 {
		return fmt.Sprintf("M%s %s A%s %s 0 1 1 %s %s A%s %s 0 1 1 %s %s Z M%s %s A%s %s 0 1 0 %s %s A%s %s 0 1 0 %s %s Z",
			num(cx), num(cy-outer), num(outer), num(outer), num(cx), num(cy+outer), num(outer), num(outer), num(cx), num(cy-outer),
			num(cx), num(cy-inner), num(inner), num(inner), num(cx), num(cy+inner), num(inner), num(inner), num(cx), num(cy-inner))
	}
	large := 0
	if to-from > math.Pi {
		large = 1
	}
	return fmt.Sprintf("M%s %s A%s %s 0 %d 1 %s %s L%s %s A%s %s 0 %d 0 %s %s Z",
		num(cx+outer*math.Cos(from)), num(cy+outer*math.Sin(from)), num(outer), num(outer), large, num(cx+outer*math.Cos(to)), num(cy+outer*math.Sin(to)),
		num(cx+inner*math.Cos(to)), num(cy+inner*math.Sin(to)), num(inner), num(inner), large, num(cx+inner*math.Cos(from)), num(cy+inner*math.Sin(from)))
}

func niceCeil(value float64) float64 {
	if value <= 0 {
		return 1
	}
	magnitude := math.Pow(10, math.Floor(math.Log10(value)))
	for _, step := range []float64{1, 2, 2.5, 5, 10} {
		if value <= step*magnitude {
			return step * magnitude
		}
	}
	return 10 * magnitude
}

func num(value float64) string {
	return strconv.FormatFloat(math.Round(value*10)/10, 'f', -1, 64)
}

func trimFloat(value float64) string {
	return strconv.FormatFloat(math.Round(value*10)/10, 'f', -1, 64)
}

func (ChartCard) componentName() string   { return "chart-card" }
func (Gauge) componentName() string       { return "gauge" }
func (AreaSeries) componentName() string  { return "area-series" }
func (StackedBars) componentName() string { return "stacked-bars" }
func (Donut) componentName() string       { return "donut" }
func (TrendLine) componentName() string   { return "trend-line" }
