package ui

import (
	"fmt"
	"strings"
	"time"
)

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

func (Gallery) componentName() string { return "gallery" }

func GallerySections(now time.Time) []GallerySection {
	empty := EmptyState{Icon: IconCrosshair, Title: "No missions match", Text: "Clear a filter to see more.", Action: WithLink{Link: Link{Label: "Clear filters", Href: "/ui"}}}
	long := strings.Repeat("A very long mission title that keeps going to test wrapping ", 3)
	return []GallerySection{
		{ID: "stat-card", Title: "Stat card", States: []GalleryState{
			{ID: "normal", Name: "normal", Component: Grid{Columns: Four{}, Items: []Component{
				StatCard{Label: "Clears tonight", Value: "4", Unit: "/ 6", Chip: "+2", Foot: "vs last night", Tone: Violet{}, Link: WithLink{Link: Link{Href: "/ui"}}},
				StatCard{Label: "Needs you", Value: "2", Chip: "bug report", Foot: "oldest 3 h", Tone: Pink{}},
				StatCard{Label: "Lives lost", Value: "1", Foot: "this week", Tone: Sage{}},
				StatCard{Label: "Player time", Value: "5.2", Unit: "h", Foot: "tonight", Tone: Neutral{}},
			}}},
			{ID: "long", Name: "long text", Component: StatCard{Label: long, Value: "12345678", Unit: "missions", Foot: long, Tone: Neutral{}}},
		}},
		{ID: "table", Title: "Table + pager", States: []GalleryState{
			{ID: "normal", Name: "normal", Component: sampleTable(25, 10000, 1)},
			{ID: "last-page", Name: "10,000 rows, last page", Component: sampleTable(10, 10000, 1000)},
			{ID: "empty", Name: "empty", Component: Table{Caption: "Missions", Columns: missionColumns(), Empty: empty}},
			{ID: "long", Name: "long text", Component: Table{Caption: "Missions", Columns: missionColumns(), Rows: []Row{missionRow(1, long, now)}, Pager: samplePager(1, 1, 1, 25)}},
		}},
		{ID: "filters", Title: "Filter bar + active filters", States: []GalleryState{
			{ID: "normal", Name: "normal", Component: sampleFilters("", Off{})},
			{ID: "active", Name: "active", Component: sampleFilters("digest", On{})},
		}},
		{ID: "status", Title: "Tags, pills, hearts, progress", States: []GalleryState{
			{ID: "normal", Name: "every tone", Component: Card{Title: "Status", Body: []Component{
				Cluster{Items: []Component{Tag{Text: "playing", Tone: Violet{}}, Tag{Text: "won", Tone: Green{}}, Tag{Text: "stuck", Tone: Red{}}, Tag{Text: "waiting CI", Tone: Amber{}}, Tag{Text: "queued", Tone: Neutral{}}, Pill{Text: "#412"}}},
				Cluster{Items: []Component{Hearts{Left: 1, Total: 3}, Hearts{Left: 3, Total: 3}, Hearts{Left: 0, Total: 3}}},
				Cluster{Items: []Component{Progress{Value: 3, Max: 5, Tone: Going{}, Label: "3 of 5 stages"}, Progress{Value: 2, Max: 5, Tone: Behind{}, Label: "behind"}, Progress{Value: 5, Max: 5, Tone: Complete{}, Label: "done"}}},
			}}},
		}},
		{ID: "walkthrough", Title: "Step bar, timeline, goals", States: []GalleryState{
			{ID: "normal", Name: "mission in progress", Component: Card{Title: "daily-digest", Body: []Component{
				StepBar{Steps: []Step{{Label: "Queued", Mark: Done{}}, {Label: "Playing", Mark: Done{}}, {Label: "CI", Mark: Failed{}}, {Label: "Checkpoint", Mark: Now{}}, {Label: "Won", Mark: Todo{}}}},
				Timeline{Items: []TimelineItem{
					{Title: "Queued", Detail: "from mission file", At: "22:00", Mark: Done{}},
					{Title: "CI red: test (ubuntu)", Detail: "player resumed with the log", At: "23:41", Mark: Failed{}},
					{Title: "Checkpoint running", At: "00:12", Mark: Now{}},
					{Title: "Win", Mark: Todo{}},
				}},
				GoalList{Goals: []Goal{
					{Text: "A digest email reaches the team", Evidence: "no mail in the outbox", Result: Unmet{}},
					{Text: "CI is green", Evidence: "all checks passed on 4f2a1c9", Result: Met{}},
					{Text: "Docs updated", Result: Unchecked{}},
				}},
			}}},
			{ID: "empty", Name: "empty", Component: Card{Title: "new-mission", Body: []Component{Timeline{}, GoalList{}}}},
		}},
		{ID: "charts", Title: "Charts", States: []GalleryState{
			{ID: "normal", Name: "normal", Component: Grid{Columns: Two{}, Items: []Component{
				ChartCard{Label: "Clear rate", Chart: Gauge{Label: "Clear rate", Value: 4, Max: 6, Caption: "4 of 6 missions won"}},
				ChartCard{Label: "Player time tonight", Value: "5.2 h", Chart: AreaSeries{Label: "Player minutes per hour", Unit: "min", Points: hours(), Now: NowAt{Index: 9}}},
				ChartCard{Label: "Clears per night", Legend: []LegendItem{{Label: "Won", Tone: ChartViolet{}}, {Label: "Stuck", Tone: ChartPink{}}}, Chart: StackedBars{Label: "Won and stuck per night", Series: []BarSeries{{Label: "Won", Tone: ChartViolet{}}, {Label: "Stuck", Tone: ChartPink{}}}, Bars: nights(), Highlight: NowAt{Index: 13}}},
				ChartCard{Label: "Outcomes", Chart: Donut{Label: "Outcomes this week", Slices: []Slice{{Label: "Won", Value: 18, Tone: ChartViolet{}}, {Label: "Stuck", Value: 4, Tone: ChartPink{}}, {Label: "Failed", Value: 2, Tone: ChartGrey{}}}}},
				ChartCard{Label: "Lives lost", Chart: TrendLine{Label: "Lives lost per night", Points: hours()[:14]}},
			}}},
			{ID: "empty", Name: "empty", Component: Grid{Columns: Two{}, Items: []Component{
				ChartCard{Label: "Clear rate", Chart: Gauge{Label: "Clear rate"}},
				ChartCard{Label: "Player time", Chart: AreaSeries{Label: "Player minutes"}},
				ChartCard{Label: "Clears per night", Chart: StackedBars{Label: "Clears"}},
				ChartCard{Label: "Outcomes", Chart: Donut{Label: "Outcomes"}},
			}}},
			{ID: "one-point", Name: "one point", Component: Grid{Columns: Two{}, Items: []Component{
				ChartCard{Label: "Player time", Chart: AreaSeries{Label: "Player minutes", Points: []Point{{Label: "22:00", Value: 40}}, Now: NowAt{Index: 0}}},
				ChartCard{Label: "Clears", Chart: StackedBars{Label: "Clears", Series: []BarSeries{{Label: "Won", Tone: ChartViolet{}}}, Bars: []Bar{{Label: "Tonight", Values: []float64{3}}}}},
				ChartCard{Label: "Outcomes", Chart: Donut{Label: "Outcomes", Slices: []Slice{{Label: "Won", Value: 1, Tone: ChartViolet{}}}}},
			}}},
		}},
		{ID: "needs", Title: "Needs-you card", States: []GalleryState{
			{ID: "normal", Name: "bug report", Component: Grid{Columns: Three{}, Items: []Component{
				NeedCard{Kind: "Bug report", Icon: IconBug, Tone: Pink{}, Age: "3 h", Title: "The player cannot reach the test database", Meta: []Component{Pill{Text: "api"}, Text{Strong: "", Sub: "daily-digest"}},
					Said:  Said{Label: "The player said", Text: "Port 5432 refuses connections inside the sandbox.", Quote: Quoted{}},
					Steps: Steps{Items: []StepItem{{Text: "Check the database is up", Action: RunCommand{Command: "pg_isready -h 127.0.0.1"}}, {Text: "Read the bug report", Action: OpenLink{Link: Link{Label: "Open report", Href: "/ui"}}}, {Text: "Queue the mission again", Action: JustDo{}}}}},
				NeedCard{Kind: "Out of lives", Icon: IconHeartBreak, Tone: Violet{}, Age: "1 d", Title: long, Said: Said{Label: "Unmet goals", Text: "A digest email reaches the team", Quote: Plain{}},
					Steps:   Steps{Items: []StepItem{{Text: "Read the walkthrough", Action: OpenLink{Link: Link{Label: "Open mission", Href: "/ui"}}}}},
					Actions: []Component{HandToAgent{Label: "Hand to agent", Prompt: "Mission daily-digest ran out of lives."}}},
			}}},
		}},
		{ID: "actions", Title: "Actions", States: []GalleryState{
			{ID: "normal", Name: "normal", Component: Card{Title: "Actions", Body: []Component{Cluster{Items: []Component{
				CommandChip{Command: "beyond start missions/daily-digest.md"},
				LinkButton{Link: Link{Label: "Open PR", Href: "/ui", Icon: IconGitPullRequest}, Style: Primary{}},
				LinkButton{Link: Link{Label: "Walkthrough", Href: "/ui"}, Style: Secondary{}},
				LinkButton{Link: Link{Label: "Raw file", Href: "/ui"}, Style: Ghost{}},
				DownloadMenu{Label: "Download", Links: []Link{{Label: "Markdown", Href: "/ui", Icon: IconFileMd}, {Label: "HTML", Href: "/ui", Icon: IconFileHtml}, {Label: "CSV", Href: "/ui", Icon: IconFileCsv}, {Label: "JSON", Href: "/ui", Icon: IconBracketsCurly}}},
				HandToAgent{Label: "Hand to agent", Prompt: "Read reports/2026-12-10-night.md and plan fixes for the stuck missions."},
				PinButton{Path: "research/realtime/README.md", Action: "/ui", Token: "token", State: NotPinned{}},
				PinButton{Path: "research/realtime/README.md", Action: "/ui", Token: "token", State: Pinned{}},
			}}}}},
		}},
		{ID: "docs", Title: "Docs", States: []GalleryState{
			{ID: "list", Name: "list", Component: Card{Title: "Library", Flush: Edge{}, Body: []Component{DocList{Docs: []DocCard{
				{Title: "Realtime quality", Path: "research/2026-11-30-realtime/README.md", Href: "/ui", Format: MarkdownDoc{}, Date: "30 Nov", Size: "18 KB", End: []Component{PinButton{Path: "research/x", Action: "/ui", Token: "t", State: Pinned{}}}},
				{Title: "Backend: Posts and feeds", Path: "Downloads/tasks-posts-CK-NEW.md", Href: "/ui", Format: MarkdownDoc{}, Date: "10 Dec", Size: "55 KB", Tags: []Component{Tag{Text: "External · team.example.com", Tone: Amber{}}, Tag{Text: "Confidential", Tone: Red{}}}},
				{Title: "Night report", Path: "reports/2026-12-10-night.html", Href: "/ui", Format: HTMLDoc{}, Date: "10 Dec", Size: "9 KB", Tags: []Component{Tag{Text: "Beyond", Tone: Violet{}}, Tag{Text: "Older export", Tone: Neutral{}}}},
				{Title: long, Path: strings.Repeat("very/long/path/", 12) + "file.md", Href: "/ui", Format: MarkdownDoc{}},
			}}}}},
			{ID: "empty", Name: "empty", Component: Card{Title: "Library", Body: []Component{DocList{Empty: EmptyState{Icon: IconBooks, Title: "Nothing pinned yet", Text: "Pin a research folder to see it here."}}}}},
			{ID: "viewer", Name: "markdown viewer", Component: sampleViewer()},
			{ID: "unviewable", Name: "unviewable", Component: DocViewer{Title: "huge.md", Path: "research/huge.md", Body: Unviewable{Reason: "The file is larger than 4 MB."}}},
		}},
		{ID: "search", Title: "Search", States: []GalleryState{
			{ID: "results", Name: "results", Component: Card{Title: "Search", Body: []Component{SearchResults{Query: "digest", Groups: []SearchGroup{
				{Title: "Missions", Icon: IconCrosshair, Total: 12, More: Link{Label: "All 12", Href: "/ui"}, Hits: []SearchHit{{Title: "Send the daily digest email", Sub: "daily-digest", Href: "/ui", Tag: Tag{Text: "won", Tone: Green{}}}, {Title: long, Sub: strings.Repeat("long-slug-", 6), Href: "/ui"}}},
				{Title: "Bugs", Icon: IconBug, Total: 1, Hits: []SearchHit{{Title: "API-001: Digest email never sends", Sub: "api/2026-12-01-api-001-digest.md", Href: "/ui", Tag: Tag{Text: "open", Tone: Red{}}}}},
			}}}}},
			{ID: "empty", Name: "no hits", Component: Card{Title: "Search", Body: []Component{SearchResults{Query: "zzz", Empty: EmptyState{Icon: IconMagnifyingGlass, Title: "Nothing matches zzz", Action: NoLink{}}}}}},
			{ID: "pin", Name: "pin form", Component: Card{Title: "Pin", Body: []Component{PinForm{Action: "/ui", Token: "t"}, PinForm{Action: "/ui", Token: "t", Value: "../etc", Problem: "\"../etc\" must be a path inside the workspace"}}}},
		}},
		{ID: "feedback", Title: "Feedback", States: []GalleryState{
			{ID: "empty", Name: "empty", Component: Card{Title: "Missions", Body: []Component{empty}}},
			{ID: "error", Name: "error", Component: ErrorState{Title: "The Arena snapshot could not be read", Text: "The board keeps the last good snapshot.", Detail: "arena ssh: exit status 255: connection refused", Retry: WithLink{Link: Link{Label: "Try again", Href: "/ui"}}}},
			{ID: "loading", Name: "loading", Component: Card{Title: "Missions", Body: []Component{Skeleton{Lines: 6}}}},
			{ID: "toast", Name: "toast", Component: Grid{Columns: Three{}, Items: []Component{Toast{Text: "Bug file saved.", Tone: Green{}}, Toast{Text: "Copied.", Tone: Neutral{}}, Toast{Text: "Could not write the file.", Tone: Red{}}}}},
			{ID: "stale", Name: "stale + down", Component: Grid{Columns: Two{}, Items: []Component{
				Staleness{State: ArenaStale{Host: "arena", Updated: now.Add(-4 * time.Minute), Now: now, Problem: "ssh timed out after 30 s."}},
				Staleness{State: ArenaDown{Host: "arena", Problem: "beyond status: no database yet; start beyond serve first."}},
			}}},
			{ID: "quality", Name: "unreadable rows", Component: Card{Title: "Data quality", Body: []Component{
				UnreadableRows{Source: "Bugs", Rows: []Problem{{Path: "trust/bad.md", Reason: "not valid UTF-8"}, {Path: "api/huge.md", Reason: "larger than the read limit"}}},
				UnreadableRows{Source: "Reports"},
			}}},
		}},
		{ID: "forms", Title: "Forms", States: []GalleryState{
			{ID: "bug", Name: "bug form", Component: BugForm{Action: "/ui", Token: "t", Folders: []string{"api", "realtime", "test"}, Values: BugValues{Folder: "api", Severity: "Medium"}, Problems: map[string]string{}}},
			{ID: "bug-error", Name: "bug form with problems", Component: BugForm{Action: "/ui", Token: "t", Folders: []string{"api"}, Values: BugValues{Folder: "api", Severity: "High"}, Problems: map[string]string{"title": "Give the bug a title.", "what": "Say what goes wrong."}}},
			{ID: "draft", Name: "draft from bug", Component: DraftFromBug{Action: "/ui", Token: "t", Bug: "API-007", Title: "Fix: badge rule toggle event always fails", Repos: []string{"api", "web"}, Repo: "api"}},
		}},
	}
}

func missionColumns() []Column {
	return []Column{
		{Label: "Mission", Sort: Sortable{Href: "/ui?sort=title", State: Unsorted{}}, Align: Left{}, Mobile: Always{}},
		{Label: "State", Sort: NotSortable{}, Align: Left{}, Mobile: Always{}},
		{Label: "Lives", Sort: Sortable{Href: "/ui?sort=-lives_left", State: SortedDown{}}, Align: Left{}, Mobile: WideOnly{}},
		{Label: "Stage", Sort: NotSortable{}, Align: Left{}, Mobile: WideOnly{}},
		{Label: "Deadline", Sort: Sortable{Href: "/ui?sort=deadline", State: Unsorted{}}, Align: Right{}, Mobile: WideOnly{}},
	}
}

func missionRow(index int, title string, now time.Time) Row {
	states := []Tag{{Text: "playing", Tone: Violet{}}, {Text: "won", Tone: Green{}}, {Text: "stuck", Tone: Red{}}, {Text: "waiting CI", Tone: Amber{}}}
	return Row{Href: fmt.Sprintf("/ui#mission-%d", index), Cells: []Component{
		Text{Strong: title, Sub: fmt.Sprintf("mission-%05d · api", index)},
		states[index%len(states)],
		Hearts{Left: index % 4, Total: 3},
		Progress{Value: index % 6, Max: 5, Tone: Going{}, Label: fmt.Sprintf("stage %d of 5", index%6)},
		Mono{Text: now.Add(time.Duration(index) * time.Hour).Format("Mon 15:04")},
	}}
}

func sampleTable(size, total, page int) Table {
	now := time.Date(2026, 12, 10, 22, 0, 0, 0, time.UTC)
	first := (page-1)*size + 1
	last := min(first+size-1, total)
	table := Table{Caption: "Missions", Columns: missionColumns(), Pager: samplePager(first, last, total, size)}
	for index := first; index <= last; index++ {
		table.Rows = append(table.Rows, missionRow(index, fmt.Sprintf("Mission number %d", index), now))
	}
	pages := (total + size - 1) / size
	table.Pager.Numbers = []PageNumber{{Label: "1", Href: "/ui?page=1", Current: currentIf(page == 1)}, {Current: Gap{}}, {Label: fmt.Sprint(pages), Href: fmt.Sprintf("/ui?page=%d", pages), Current: currentIf(page == pages)}}
	if page > 1 {
		table.Pager.Prev = WithLink{Link: Link{Href: fmt.Sprintf("/ui?page=%d", page-1)}}
	}
	if page < pages {
		table.Pager.Next = WithLink{Link: Link{Href: fmt.Sprintf("/ui?page=%d", page+1)}}
	}
	return table
}

func samplePager(first, last, total, size int) Pager {
	return Pager{First: first, Last: last, Total: total, Size: size, Sizes: []int{10, 25, 50, 100}, Action: "/ui", Prev: NoLink{}, Next: NoLink{},
		Numbers: []PageNumber{{Label: "1", Href: "/ui", Current: IsCurrent{}}}, Keep: []Hidden{{Name: "sort", Value: "-found"}}}
}

func currentIf(current bool) Current {
	if current {
		return IsCurrent{}
	}
	return NotCurrent{}
}

func sampleFilters(search string, checked Checked) Component {
	bar := FilterBar{Action: "/ui", Search: SearchBox{Name: "q", Value: search, Placeholder: "Search missions", Label: "Search missions"}, Groups: []FilterGroup{
		{Key: "state", Label: "State", Input: Choices{Options: []Option{{Value: "playing", Label: "playing", Count: 4, Checked: checked}, {Value: "won", Label: "won", Count: 18, Checked: Off{}}, {Value: "stuck", Label: "stuck", Count: 2, Checked: Off{}}}}},
		{Key: "deadline", Label: "Deadline", Input: DayRange{}},
		{Key: "lives_lost", Label: "Lives lost", Input: NumberRange{}},
		{Key: "repo", Label: "Repo", Input: Choices{Options: []Option{{Value: "api", Label: "api", Count: 20, Checked: Off{}}}}},
	}}
	if _, on := checked.(On); !on {
		return bar
	}
	bar.Groups[0].Active = 1
	return Card{Body: []Component{bar, ActiveFilters{Chips: []Link{{Label: "Search: " + search, Href: "/ui"}, {Label: "State: playing", Href: "/ui"}}, Clear: "/ui"}}}
}

func sampleViewer() Component {
	rendered, err := RenderMarkdown("# Realtime quality\n\nJoin time fell from **2.1 s** to 0.9 s.\n\n## Findings\n\n| Metric | Before | After |\n|---|---|---|\n| Join | 2.1 s | 0.9 s |\n\n```\nbeyond status --json\n```\n\n<script>alert(1)</script>\n\n[bad](javascript:alert(1))\n")
	if err != nil {
		return ErrorState{Title: "Markdown failed", Detail: err.Error(), Retry: NoLink{}}
	}
	return DocViewer{Title: "Realtime quality", Path: "research/2026-11-30-realtime/README.md", Body: rendered,
		Outline: DocOutline{Headings: []Link{{Label: "Findings", Href: "#findings"}}}, Tools: []Component{DownloadMenu{Label: "Download", Links: []Link{{Label: "Markdown", Href: "/ui", Icon: IconFileMd}}}}}
}

func hours() []Point {
	values := []float64{0, 0, 12, 40, 55, 60, 60, 48, 30, 52, 0, 0, 0, 0, 10, 20, 35, 60, 60, 44, 20, 0, 0, 5}
	points := make([]Point, len(values))
	for index, value := range values {
		points[index] = Point{Label: fmt.Sprintf("%02d:00", (22+index)%24), Value: value}
	}
	return points
}

func nights() []Bar {
	bars := make([]Bar, 14)
	for index := range bars {
		bars[index] = Bar{Label: time.Date(2026, 11, 27+index, 0, 0, 0, 0, time.UTC).Format("2 Jan"), Values: []float64{float64((index*7)%5 + 1), float64(index % 3)}}
	}
	return bars
}
func (GallerySection) componentName() string { return "frame" }
