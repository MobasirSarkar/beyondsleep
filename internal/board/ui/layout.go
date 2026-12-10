package ui

func (p Page) Slots() []Slot {
	return []Slot{
		{ID: "nav", Body: []Component{p.Nav}},
		{ID: "alerts", Body: []Component{p.Alerts}},
		{ID: "arena", Body: []Component{ArenaBadge{State: p.Arena}}},
		{ID: "stale", Body: []Component{Staleness{State: p.Arena}}},
	}
}

func (p Page) LiveParts() []LivePart {
	var parts []LivePart
	for _, slot := range p.Slots() {
		parts = append(parts, LivePart(slot))
	}
	for _, component := range p.Body {
		parts = append(parts, regionsIn(component)...)
	}
	return parts
}

func regionsIn(component Component) []LivePart {
	var children []Component
	switch c := component.(type) {
	case Region:
		return []LivePart{{ID: c.ID, Body: c.Body}}
	case Grid:
		children = c.Items
	case Card:
		children = c.Body
	case Cluster:
		children = c.Items
	}
	var parts []LivePart
	for _, child := range children {
		parts = append(parts, regionsIn(child)...)
	}
	return parts
}

func (ArenaLive) isArenaState()    {}
func (ArenaStale) isArenaState()   {}
func (ArenaDown) isArenaState()    {}
func (ArenaWaiting) isArenaState() {}

func (Four) columnsClass() string        { return "r4" }
func (Three) columnsClass() string       { return "r3" }
func (Two) columnsClass() string         { return "r2" }
func (MainAndSide) columnsClass() string { return "split" }
func (WideAndSide) columnsClass() string { return "wide" }

func (Padded) isFlush() {}
func (Edge) isFlush()   {}

func (Page) componentName() string       { return "page" }
func (PageHead) componentName() string   { return "page-head" }
func (Grid) componentName() string       { return "grid" }
func (Cluster) componentName() string    { return "cluster" }
func (Region) componentName() string     { return "region" }
func (Slot) componentName() string       { return "slot" }
func (Nav) componentName() string        { return "nav" }
func (ArenaBadge) componentName() string { return "arena-badge" }
func (Card) componentName() string       { return "card" }
