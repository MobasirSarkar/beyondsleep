package ui

func (Done) markClass() string   { return "done" }
func (Now) markClass() string    { return "now" }
func (Failed) markClass() string { return "bad" }
func (Todo) markClass() string   { return "todo" }

func (Met) goalClass() string       { return "y" }
func (Unmet) goalClass() string     { return "x" }
func (Unchecked) goalClass() string { return "n" }

func (Tag) componentName() string            { return "tag" }
func (Pill) componentName() string           { return "pill" }
func (Hearts) componentName() string         { return "hearts" }
func (StepBar) componentName() string        { return "step-bar" }
func (Timeline) componentName() string       { return "timeline" }
func (GoalList) componentName() string       { return "goal-list" }
func (Staleness) componentName() string      { return "staleness" }
func (UnreadableRows) componentName() string { return "unreadable-rows" }
func (Badge) componentName() string          { return "badge" }
