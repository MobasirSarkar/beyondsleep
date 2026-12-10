package ui

func (EmptyState) componentName() string    { return "empty-state" }
func (ErrorState) componentName() string    { return "error-state" }
func (Skeleton) componentName() string      { return "skeleton" }
func (Toast) componentName() string         { return "toast" }
func (Popover) componentName() string       { return "popover" }
func (BugForm) componentName() string       { return "bug-form" }
func (DraftFromBug) componentName() string  { return "draft-from-bug" }
func (SearchPalette) componentName() string { return "search-palette" }
func (Notes) componentName() string         { return "notes" }
func (SearchResults) componentName() string { return "search-results" }
func (PinForm) componentName() string       { return "pin-form" }
