package ui

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"math"
	"strings"
	"time"
)

//go:embed templates/*.tmpl
var templateFiles embed.FS

//go:embed assets
var assetFiles embed.FS

func Assets() fs.FS {
	sub, err := fs.Sub(assetFiles, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}

type Renderer struct{ templates *template.Template }

func NewRenderer() (*Renderer, error) {
	renderer := &Renderer{}
	parsed, err := template.New("ui").Funcs(renderer.funcs()).ParseFS(templateFiles, "templates/*.tmpl")
	if err != nil {
		return nil, err
	}
	renderer.templates = parsed
	return renderer, nil
}

func (r *Renderer) Render(out io.Writer, component Component) error {
	return r.templates.ExecuteTemplate(out, component.componentName(), component)
}

func (r *Renderer) render(component Component) (template.HTML, error) {
	if component == nil {
		return "", fmt.Errorf("ui: nil component")
	}
	var out bytes.Buffer
	if err := r.templates.ExecuteTemplate(&out, component.componentName(), component); err != nil {
		return "", err
	}
	return template.HTML(out.String()), nil
}

func (r *Renderer) funcs() template.FuncMap {
	return template.FuncMap{
		"render":       r.render,
		"icon":         iconOf,
		"tone":         func(t Tone) string { return t.toneClass() },
		"mark":         func(m Mark) string { return m.markClass() },
		"goal":         func(g GoalResult) string { return g.goalClass() },
		"align":        func(a Align) string { return a.alignClass() },
		"visible":      func(v Visibility) string { return v.visibilityClass() },
		"columns":      func(c Columns) string { return c.columnsClass() },
		"button":       func(s ButtonStyle) string { return s.buttonClass() },
		"progress":     func(p ProgressTone) string { return p.progressClass() },
		"chartTone":    func(c ChartTone) string { return c.chartClass() },
		"docFormat":    func(f DocFormat) string { return f.formatClass() },
		"ariaSort":     func(s SortState) string { return s.ariaSort() },
		"link":         asLink,
		"sortable":     asSortable,
		"choices":      asChoices,
		"dayRange":     asDayRange,
		"numberRange":  asNumberRange,
		"textMatch":    asTextMatch,
		"checked":      func(c Checked) bool { _, on := c.(On); return on },
		"current":      func(c Current) string { return currentName(c) },
		"edge":         func(f Flush) bool { _, edge := f.(Edge); return edge },
		"pinned":       func(s PinState) bool { _, pinned := s.(Pinned); return pinned },
		"quoted":       func(q Quote) bool { _, quoted := q.(Quoted); return quoted },
		"stepCommand":  asRunCommand,
		"stepLink":     asOpenLink,
		"markdown":     asMarkdown,
		"framed":       asFramed,
		"unviewable":   asUnviewable,
		"arena":        arenaViewOf,
		"hearts":       heartsOf,
		"progressBar":  progressOf,
		"staleness":    func(s ArenaState) Staleness { return Staleness{State: s} },
		"fileLink":     fileLink,
		"commandChip":  func(command string) CommandChip { return CommandChip{Command: command} },
		"iconMoonLogo": func() Icon { return IconMoon },
		"iconSearch":   func() Icon { return IconMagnifyingGlass },
		"iconWifiOff":  func() Icon { return IconWifiSlash },
		"iconCopy":     func() Icon { return IconCopy },
		"iconCheck":    func() Icon { return IconCheck },
		"iconX":        func() Icon { return IconX },
		"iconLeft":     func() Icon { return IconCaretLeft },
		"iconRight":    func() Icon { return IconCaretRight },
		"iconDown":     func() Icon { return IconCaretDown },
		"iconArrow":    func() Icon { return IconArrowRight },
		"iconDownload": func() Icon { return IconDownloadSimple },
		"iconPin":      func() Icon { return IconPushPin },
		"iconUnpin":    func() Icon { return IconPushPinSlash },
		"iconSave":     func() Icon { return IconFileText },
		"iconSend":     func() Icon { return IconPaperPlaneTilt },
		"iconHeart":    func() Icon { return IconHeart },
		"iconFunnel":   func() Icon { return IconFunnel },
		"iconWarning":  func() Icon { return IconWarningCircle },
		"iconFileMd":   func() Icon { return IconFileMd },
		"iconFileHtml": func() Icon { return IconFileHtml },
		"iconTerminal": func() Icon { return IconTerminal },
		"iconBell":     func() Icon { return IconBell },
		"iconSortUp":   func() Icon { return IconSortAscending },
		"iconSortDown": func() Icon { return IconSortDescending },
		"iconSort":     func() Icon { return IconCaretUpDown },
		"field":        fieldOf,
		"list":         func(items ...string) []string { return items },
		"seq":          func(n int) []int { return make([]int, max(0, n)) },
		"add":          func(a, b int) int { return a + b },
	}
}

func asLink(m MaybeLink) *Link {
	if with, isWith := m.(WithLink); isWith {
		return &with.Link
	}
	return nil
}

func asSortable(s ColumnSort) *Sortable {
	if sortable, isSortable := s.(Sortable); isSortable {
		return &sortable
	}
	return nil
}

func asChoices(f FilterInput) *Choices {
	if choices, is := f.(Choices); is {
		return &choices
	}
	return nil
}

func asDayRange(f FilterInput) *DayRange {
	if days, is := f.(DayRange); is {
		return &days
	}
	return nil
}

func asNumberRange(f FilterInput) *NumberRange {
	if numbers, is := f.(NumberRange); is {
		return &numbers
	}
	return nil
}

func asTextMatch(f FilterInput) *TextMatch {
	if text, is := f.(TextMatch); is {
		return &text
	}
	return nil
}

func asRunCommand(a StepAction) *RunCommand {
	if command, is := a.(RunCommand); is {
		return &command
	}
	return nil
}

func asOpenLink(a StepAction) *OpenLink {
	if open, is := a.(OpenLink); is {
		return &open
	}
	return nil
}

func asMarkdown(b DocBody) *RenderedMarkdown {
	if rendered, is := b.(RenderedMarkdown); is {
		return &rendered
	}
	return nil
}

func asFramed(b DocBody) *FramedHTML {
	if framed, is := b.(FramedHTML); is {
		return &framed
	}
	return nil
}

func asUnviewable(b DocBody) *Unviewable {
	if unviewable, is := b.(Unviewable); is {
		return &unviewable
	}
	return nil
}

func currentName(c Current) string {
	switch c.(type) {
	case IsCurrent:
		return "current"
	case Gap:
		return "gap"
	case NotCurrent:
	}
	return "other"
}

type arenaView struct {
	Host   string
	Status string
	Dot    string
	Detail string
	Bar    string
}

func arenaViewOf(state ArenaState) arenaView {
	switch s := state.(type) {
	case ArenaLive:
		return arenaView{Host: s.Host, Status: "Arena live", Dot: "live", Detail: "updated " + ago(s.Now.Sub(s.Updated))}
	case ArenaStale:
		return arenaView{Host: s.Host, Status: "Arena stale", Dot: "live stale", Detail: "last good " + ago(s.Now.Sub(s.Updated)), Bar: s.Problem}
	case ArenaDown:
		return arenaView{Host: s.Host, Status: "Arena unreachable", Dot: "live down", Detail: "no snapshot yet", Bar: s.Problem}
	case ArenaWaiting:
		return arenaView{Host: s.Host, Status: "Connecting", Dot: "live wait", Detail: "first snapshot pending"}
	}
	return arenaView{Status: "Unknown", Dot: "live wait"}
}

func ago(elapsed time.Duration) string {
	switch {
	case elapsed < time.Minute:
		return fmt.Sprintf("%d s ago", max(0, int(elapsed.Seconds())))
	case elapsed < time.Hour:
		return fmt.Sprintf("%d min ago", int(elapsed.Minutes()))
	case elapsed < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(elapsed.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(elapsed.Hours()/24))
}

type heartView struct{ Full bool }

func heartsOf(h Hearts) []heartView {
	total := min(max(h.Total, 0), 9)
	hearts := make([]heartView, total)
	for index := range hearts {
		hearts[index].Full = index < h.Left
	}
	return hearts
}

type progressView struct {
	Width string
	Class string
}

func progressOf(p Progress) progressView {
	fraction := 0.0
	if p.Max > 0 {
		fraction = math.Max(0, math.Min(1, float64(p.Value)/float64(p.Max)))
	}
	return progressView{Width: num(110 * fraction), Class: p.Tone.progressClass()}
}

type fieldView struct {
	Name, Label, Hint, Value, Problem string
}

func fieldOf(name, label, hint, value string, problems map[string]string) fieldView {
	return fieldView{Name: name, Label: label, Hint: hint, Value: value, Problem: problems[name]}
}

func fileLink(href string) bool {
	return strings.Contains(href, "/raw/")
}
