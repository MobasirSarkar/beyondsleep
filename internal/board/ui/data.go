package ui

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

func (Left) alignClass() string  { return "" }
func (Right) alignClass() string { return "r" }

//sumtype:decl
type ColumnSort interface{ isColumnSort() }

type NotSortable struct{}

type Sortable struct {
	Href  string
	State SortState
}

func (NotSortable) isColumnSort() {}
func (Sortable) isColumnSort()    {}

//sumtype:decl
type SortState interface{ ariaSort() string }

type Unsorted struct{}

type SortedUp struct{}

type SortedDown struct{}

func (Unsorted) ariaSort() string   { return "" }
func (SortedUp) ariaSort() string   { return "ascending" }
func (SortedDown) ariaSort() string { return "descending" }

//sumtype:decl
type Visibility interface{ visibilityClass() string }

type Always struct{}

type WideOnly struct{}

func (Always) visibilityClass() string   { return "" }
func (WideOnly) visibilityClass() string { return "hide-s" }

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

func (IsCurrent) isCurrent()  {}
func (NotCurrent) isCurrent() {}
func (Gap) isCurrent()        {}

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

func (Choices) isFilterInput()     {}
func (DayRange) isFilterInput()    {}
func (NumberRange) isFilterInput() {}
func (TextMatch) isFilterInput()   {}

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

func (On) isChecked()  {}
func (Off) isChecked() {}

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

func (Going) progressClass() string    { return "" }
func (Behind) progressClass() string   { return "bad" }
func (Complete) progressClass() string { return "done" }

func (StatCard) componentName() string      { return "stat-card" }
func (Table) componentName() string         { return "table" }
func (Pager) componentName() string         { return "pager" }
func (FilterBar) componentName() string     { return "filter-bar" }
func (ActiveFilters) componentName() string { return "active-filters" }
func (SearchBox) componentName() string     { return "search-box" }
func (Text) componentName() string          { return "text" }
func (Mono) componentName() string          { return "mono" }
func (Progress) componentName() string      { return "progress" }
