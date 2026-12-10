package ui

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
	Action string
	Hint   string
}

type Notes struct {
	Text string
	Icon Icon
}

func (EmptyState) componentName() string    { return "empty-state" }
func (ErrorState) componentName() string    { return "error-state" }
func (Skeleton) componentName() string      { return "skeleton" }
func (Toast) componentName() string         { return "toast" }
func (Popover) componentName() string       { return "popover" }
func (BugForm) componentName() string       { return "bug-form" }
func (DraftFromBug) componentName() string  { return "draft-from-bug" }
func (SearchPalette) componentName() string { return "search-palette" }
func (Notes) componentName() string         { return "notes" }
