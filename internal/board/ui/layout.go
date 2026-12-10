package ui

import "time"

type Page struct {
	Title   string
	Nav     Nav
	Arena   ArenaState
	Alerts  Popover
	Head    PageHead
	Body    []Component
	Palette SearchPalette
	Live    string
}

type ArenaBadge struct{ State ArenaState }

type Slot struct {
	ID   string
	Body []Component
}

type LivePart struct {
	ID   string
	Body []Component
}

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

type Nav struct {
	Current string
	Items   []NavItem
}

type NavItem struct {
	Key   string
	Label string
	Href  string
	Icon  Icon
	Count int
}

//sumtype:decl
type ArenaState interface{ isArenaState() }

type ArenaLive struct {
	Host    string
	Updated time.Time
	Now     time.Time
}

type ArenaStale struct {
	Host    string
	Updated time.Time
	Now     time.Time
	Problem string
}

type ArenaDown struct {
	Host    string
	Problem string
}

type ArenaWaiting struct{ Host string }

func (ArenaLive) isArenaState()    {}
func (ArenaStale) isArenaState()   {}
func (ArenaDown) isArenaState()    {}
func (ArenaWaiting) isArenaState() {}

type PageHead struct {
	Title    string
	Subtitle string
	Tools    []Component
}

type Grid struct {
	Columns Columns
	Items   []Component
}

//sumtype:decl
type Columns interface{ columnsClass() string }

type Four struct{}

type Three struct{}

type Two struct{}

type MainAndSide struct{}

type WideAndSide struct{}

func (Four) columnsClass() string        { return "r4" }
func (Three) columnsClass() string       { return "r3" }
func (Two) columnsClass() string         { return "r2" }
func (MainAndSide) columnsClass() string { return "split" }
func (WideAndSide) columnsClass() string { return "wide" }

type Cluster struct{ Items []Component }

type Region struct {
	ID   string
	Body []Component
}

type Card struct {
	Title  string
	Icon   Icon
	Count  string
	Action MaybeLink
	Body   []Component
	Flush  Flush
}

//sumtype:decl
type Flush interface{ isFlush() }

type Padded struct{}

type Edge struct{}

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
