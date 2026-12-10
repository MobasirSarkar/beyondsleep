package ui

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

func (Done) markClass() string   { return "done" }
func (Now) markClass() string    { return "now" }
func (Failed) markClass() string { return "bad" }
func (Todo) markClass() string   { return "todo" }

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

func (Met) goalClass() string       { return "y" }
func (Unmet) goalClass() string     { return "x" }
func (Unchecked) goalClass() string { return "n" }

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

type Person struct {
	Badge Badge
	Title string
	Sub   string
}

func (Tag) componentName() string            { return "tag" }
func (Pill) componentName() string           { return "pill" }
func (Hearts) componentName() string         { return "hearts" }
func (StepBar) componentName() string        { return "step-bar" }
func (Timeline) componentName() string       { return "timeline" }
func (GoalList) componentName() string       { return "goal-list" }
func (Staleness) componentName() string      { return "staleness" }
func (UnreadableRows) componentName() string { return "unreadable-rows" }
func (Badge) componentName() string          { return "badge" }
func (Person) componentName() string         { return "person" }
