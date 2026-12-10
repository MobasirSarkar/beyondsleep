package ui

func (Left) alignClass() string  { return "" }
func (Right) alignClass() string { return "r" }

func (NotSortable) isColumnSort() {}
func (Sortable) isColumnSort()    {}

func (Unsorted) ariaSort() string   { return "" }
func (SortedUp) ariaSort() string   { return "ascending" }
func (SortedDown) ariaSort() string { return "descending" }

func (Always) visibilityClass() string   { return "" }
func (WideOnly) visibilityClass() string { return "hide-s" }

func (IsCurrent) isCurrent()  {}
func (NotCurrent) isCurrent() {}
func (Gap) isCurrent()        {}

func (Choices) isFilterInput()     {}
func (DayRange) isFilterInput()    {}
func (NumberRange) isFilterInput() {}
func (TextMatch) isFilterInput()   {}

func (On) isChecked()  {}
func (Off) isChecked() {}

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
func (PlainText) componentName() string     { return "plain-text" }
func (Blank) componentName() string         { return "blank" }
func (Progress) componentName() string      { return "progress" }
