package ui

func (Primary) buttonClass() string   { return "btn primary" }
func (Secondary) buttonClass() string { return "btn" }
func (Ghost) buttonClass() string     { return "btn ghost" }

func (Pinned) isPinState()    {}
func (NotPinned) isPinState() {}

func (RunCommand) isStepAction() {}
func (OpenLink) isStepAction()   {}
func (JustDo) isStepAction()     {}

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
