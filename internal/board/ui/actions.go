package ui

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

func (Primary) buttonClass() string   { return "btn primary" }
func (Secondary) buttonClass() string { return "btn" }
func (Ghost) buttonClass() string     { return "btn ghost" }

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

func (Pinned) isPinState()    {}
func (NotPinned) isPinState() {}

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

func (RunCommand) isStepAction() {}
func (OpenLink) isStepAction()   {}
func (JustDo) isStepAction()     {}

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

func (Quoted) isQuote() {}
func (Plain) isQuote()  {}

func (CommandChip) componentName() string  { return "command-chip" }
func (LinkButton) componentName() string   { return "link-button" }
func (DownloadMenu) componentName() string { return "download-menu" }
func (HandToAgent) componentName() string  { return "hand-to-agent" }
func (SaveButton) componentName() string   { return "save-button" }
func (PinButton) componentName() string    { return "pin-button" }
func (Steps) componentName() string        { return "steps" }
func (NeedCard) componentName() string     { return "need-card" }
