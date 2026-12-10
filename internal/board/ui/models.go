package ui

import (
	"html/template"
	"time"
)

const (
	chartWidth  = 320.0
	chartHeight = 140.0
	chartPad    = 6.0
)

type CommandChip struct{ Command string }

type LinkButton struct {
	Link  Link
	Style ButtonStyle
}

//sumtype:decl
type ButtonStyle interface{ buttonClass() string }

type Primary struct{}

type Secondary struct{}

type Ghost struct{}

type DownloadMenu struct {
	Label string
	Links []Link
}

type SaveButton struct {
	Label  string
	Action string
	Token  string
	Fields []Hidden
}

type HandToAgent struct {
	Label  string
	Prompt string
}

type PinButton struct {
	Path   string
	Action string
	Token  string
	State  PinState
}

//sumtype:decl
type PinState interface{ isPinState() }

type Pinned struct{}

type NotPinned struct{}

type Steps struct{ Items []StepItem }

type StepItem struct {
	Text   string
	Action StepAction
}

//sumtype:decl
type StepAction interface{ isStepAction() }

type RunCommand struct{ Command string }

type OpenLink struct{ Link Link }

type JustDo struct{}

type NeedCard struct {
	Kind    string
	Icon    Icon
	Tone    Tone
	Age     string
	Title   string
	Meta    []Component
	Said    Said
	Steps   Steps
	Actions []Component
}

type Said struct {
	Label string
	Text  string
	Quote Quote
}

//sumtype:decl
type Quote interface{ isQuote() }

type Quoted struct{}

type Plain struct{}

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

type ChartGrey struct{}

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

type gaugeView struct {
	Track, Fill string
	Percent     string
	Empty       bool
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

type Component interface{ componentName() string }

type Icon struct {
	name  string
	paths []string
}

type iconView struct {
	Class string
	Paths []string
}

//sumtype:decl
type Tone interface{ toneClass() string }

type Neutral struct{}

type Violet struct{}

type Pink struct{}

type Sage struct{}

type Red struct{}

type Amber struct{}

type Green struct{}

type Link struct {
	Label string
	Href  string
	Icon  Icon
}

//sumtype:decl
type MaybeLink interface{ isMaybeLink() }

type WithLink struct{ Link Link }

type NoLink struct{}

type StatCard struct {
	Label string
	Value string
	Unit  string
	Chip  string
	Foot  string
	Tone  Tone
	Link  MaybeLink
	Icon  Icon
}

type Table struct {
	Caption string
	Columns []Column
	Rows    []Row
	Empty   EmptyState
	Pager   Pager
}

type Column struct {
	Label  string
	Align  Align
	Sort   ColumnSort
	Mobile Visibility
}

//sumtype:decl
type Align interface{ alignClass() string }

type Left struct{}

type Right struct{}

//sumtype:decl
type ColumnSort interface{ isColumnSort() }

type NotSortable struct{}

type Sortable struct {
	Href  string
	State SortState
}

//sumtype:decl
type SortState interface{ ariaSort() string }

type Unsorted struct{}

type SortedUp struct{}

type SortedDown struct{}

//sumtype:decl
type Visibility interface{ visibilityClass() string }

type Always struct{}

type WideOnly struct{}

type Row struct {
	Href  string
	Cells []Component
}

type Pager struct {
	First   int
	Last    int
	Total   int
	Prev    MaybeLink
	Next    MaybeLink
	Numbers []PageNumber
	Size    int
	Sizes   []int
	Action  string
	Keep    []Hidden
}

type PageNumber struct {
	Label   string
	Href    string
	Current Current
}

//sumtype:decl
type Current interface{ isCurrent() }

type IsCurrent struct{}

type NotCurrent struct{}

type Gap struct{}

type Hidden struct {
	Name  string
	Value string
}

type FilterBar struct {
	Action string
	Search SearchBox
	Groups []FilterGroup
	Keep   []Hidden
}

type FilterGroup struct {
	Key    string
	Label  string
	Active int
	Input  FilterInput
}

//sumtype:decl
type FilterInput interface{ isFilterInput() }

type Choices struct{ Options []Option }

type DayRange struct{ From, To string }

type NumberRange struct{ Min, Max string }

type TextMatch struct{ Value string }

type Option struct {
	Value   string
	Label   string
	Count   int
	Checked Checked
}

//sumtype:decl
type Checked interface{ isChecked() }

type On struct{}

type Off struct{}

type ActiveFilters struct {
	Chips []Link
	Clear string
}

type SearchBox struct {
	Name        string
	Value       string
	Placeholder string
	Label       string
}

type Text struct {
	Strong string
	Sub    string
}

type Mono struct{ Text string }

type PlainText struct{ Text string }

type Blank struct{ Label string }

type Progress struct {
	Value int
	Max   int
	Tone  ProgressTone
	Label string
}

//sumtype:decl
type ProgressTone interface{ progressClass() string }

type Going struct{}

type Behind struct{}

type Complete struct{}

type DocCard struct {
	Title  string
	Path   string
	Href   string
	Format DocFormat
	Date   string
	Size   string
	Tags   []Component
	End    []Component
}

//sumtype:decl
type DocFormat interface{ formatClass() string }

type MarkdownDoc struct{}

type HTMLDoc struct{}

type DocList struct {
	Docs  []DocCard
	Empty EmptyState
}

type DocViewer struct {
	Title   string
	Path    string
	Body    DocBody
	Outline DocOutline
	Tools   []Component
}

//sumtype:decl
type DocBody interface{ isDocBody() }

type RenderedMarkdown struct{ HTML template.HTML }

type FramedHTML struct{ Src string }

type Unviewable struct{ Reason string }

type DocOutline struct{ Headings []Link }

type EmptyState struct {
	Icon   Icon
	Title  string
	Text   string
	Action MaybeLink
}

type ErrorState struct {
	Title  string
	Text   string
	Detail string
	Retry  MaybeLink
}

type Skeleton struct{ Lines int }

type Toast struct {
	Text string
	Tone Tone
}

type Popover struct {
	Label string
	Title string
	Items []PopItem
	All   MaybeLink
	Count int
}

type PopItem struct {
	Badge Badge
	Title string
	Sub   string
	Href  string
}

type BugForm struct {
	Action   string
	Token    string
	Folders  []string
	Values   BugValues
	Problems map[string]string
}

type BugValues struct {
	Title    string
	Folder   string
	Severity string
	Repo     string
	Where    string
	What     string
	Check    string
	Fix      string
}

type DraftFromBug struct {
	Action string
	Token  string
	Bug    string
	Title  string
	Repos  []string
	Repo   string
}

type SearchPalette struct {
	Action  string
	Results string
	Hint    string
}

type SearchResults struct {
	Query  string
	Groups []SearchGroup
	Empty  EmptyState
}

type SearchGroup struct {
	Title string
	Icon  Icon
	Total int
	More  Link
	Hits  []SearchHit
}

type SearchHit struct {
	Title string
	Sub   string
	Href  string
	Tag   Component
}

type PinForm struct {
	Action  string
	Token   string
	Value   string
	Problem string
}

type Notes struct {
	Text string
	Icon Icon
}

type GallerySection struct {
	ID     string
	Title  string
	States []GalleryState
}

type GalleryState struct {
	ID        string
	Name      string
	Component Component
}

type Gallery struct {
	Sections []GallerySection
	Frame    string
}

type Page struct {
	Title   string
	Nav     Nav
	Arena   ArenaState
	Alerts  Popover
	Head    PageHead
	Body    []Component
	Palette SearchPalette
	Live    string
}

type ArenaBadge struct{ State ArenaState }

type Slot struct {
	ID   string
	Body []Component
}

type LivePart struct {
	ID   string
	Body []Component
}

type Nav struct {
	Current string
	Items   []NavItem
}

type NavItem struct {
	Key   string
	Label string
	Href  string
	Icon  Icon
	Count int
}

//sumtype:decl
type ArenaState interface{ isArenaState() }

type ArenaLive struct {
	Host    string
	Updated time.Time
	Now     time.Time
}

type ArenaStale struct {
	Host    string
	Updated time.Time
	Now     time.Time
	Problem string
}

type ArenaDown struct {
	Host    string
	Problem string
}

type ArenaWaiting struct{ Host string }

type PageHead struct {
	Title    string
	Subtitle string
	Tools    []Component
}

type Grid struct {
	Columns Columns
	Items   []Component
}

//sumtype:decl
type Columns interface{ columnsClass() string }

type Four struct{}

type Three struct{}

type Two struct{}

type MainAndSide struct{}

type WideAndSide struct{}

type Cluster struct{ Items []Component }

type Region struct {
	ID   string
	Body []Component
}

type Card struct {
	Title  string
	Icon   Icon
	Count  string
	Action MaybeLink
	Body   []Component
	Flush  Flush
}

//sumtype:decl
type Flush interface{ isFlush() }

type Padded struct{}

type Edge struct{}

type Renderer struct{ templates *template.Template }

type arenaView struct {
	Host   string
	Status string
	Dot    string
	Detail string
	Bar    string
}

type heartView struct{ Full bool }

type progressView struct {
	Width string
	Class string
}

type fieldView struct {
	Name, Label, Hint, Value, Problem string
}

type Tag struct {
	Text string
	Tone Tone
}

type Pill struct{ Text string }

type Hearts struct {
	Left  int
	Total int
}

type StepBar struct{ Steps []Step }

type Step struct {
	Label string
	Mark  Mark
}

//sumtype:decl
type Mark interface{ markClass() string }

type Done struct{}

type Now struct{}

type Failed struct{}

type Todo struct{}

type Timeline struct{ Items []TimelineItem }

type TimelineItem struct {
	Title  string
	Detail string
	At     string
	Mark   Mark
}

type GoalList struct{ Goals []Goal }

type Goal struct {
	Text     string
	Evidence string
	Result   GoalResult
}

//sumtype:decl
type GoalResult interface{ goalClass() string }

type Met struct{}

type Unmet struct{}

type Unchecked struct{}

type Staleness struct{ State ArenaState }

type UnreadableRows struct {
	Source string
	Rows   []Problem
}

type Problem struct {
	Path   string
	Reason string
}

type Badge struct {
	Icon Icon
	Tone Tone
}
