package serve

import (
	"maps"
	"slices"

	"github.com/MobasirSarkar/beyondsleep/internal/claude"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

func (PlayersInLog) isPlayerView() {}
func (PlayersInTab) isPlayerView() {}

func (paneWaiting) isPaneState() {}
func (paneClaimed) isPaneState() {}
func (paneRunning) isPaneState() {}
func (paneClosed) isPaneState()  {}
func (paneQuit) isPaneState()    {}

func newPane(missionID id.Mission, token RunToken, invocation claude.Invocation) *pane {
	opened := &pane{mission: missionID, token: token, invocation: invocation, wake: make(chan struct{}, wakeBuffer)}
	opened.state.Store(&paneStatus{state: paneWaiting{}})
	return opened
}

func (p *pane) current() paneState {
	return p.state.Load().state
}

// move changes the state only from the state its caller saw, so two reports
// that race cannot both win.
func (p *pane) move(from *paneStatus, to paneState) bool {
	if !p.state.CompareAndSwap(from, &paneStatus{state: to}) {
		return false
	}
	p.notify()
	return true
}

// claim hands the invocation to the first beyond player that asks for it.
func (p *pane) claim() bool {
	seen := p.state.Load()
	if _, waiting := seen.state.(paneWaiting); !waiting {
		return false
	}
	return p.move(seen, paneClaimed{})
}

func (p *pane) run(running paneRunning) bool {
	seen := p.state.Load()
	if _, claimed := seen.state.(paneClaimed); !claimed {
		return false
	}
	return p.move(seen, running)
}

func (p *pane) end(ended paneState) {
	for {
		seen := p.state.Load()
		switch seen.state.(type) {
		case paneClosed, paneQuit:
			return
		case paneWaiting, paneClaimed, paneRunning:
		}
		if p.move(seen, ended) {
			return
		}
	}
}

func (p *pane) turnEnded() {
	p.turns.Add(1)
	p.notify()
}

// Claude reports the session's whole cost so far, so a late report never lowers it.
func (p *pane) reportCost(cost money.USD) {
	for {
		seen := p.costCents.Load()
		if cost.Cents() <= seen || p.costCents.CompareAndSwap(seen, cost.Cents()) {
			p.notify()
			return
		}
	}
}

func (p *pane) spentSince(baseline int64) money.USD {
	spent, err := money.FromCents(max(p.costCents.Load()-baseline, 0))
	if err != nil {
		return money.USD{}
	}
	return spent
}

func (p *pane) notify() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func newPaneBook() *paneBook {
	book := &paneBook{}
	book.current.Store(&map[RunToken]*pane{})
	return book
}

func (b *paneBook) add(opened *pane) {
	b.update(func(next map[RunToken]*pane) bool {
		next[opened.token] = opened
		return true
	})
}

// remove reports whether this call took the pane out, so only one caller closes its tab.
func (b *paneBook) remove(gone *pane) bool {
	return b.update(func(next map[RunToken]*pane) bool {
		if next[gone.token] != gone {
			return false
		}
		delete(next, gone.token)
		return true
	})
}

func (b *paneBook) update(change func(map[RunToken]*pane) bool) bool {
	for {
		seen := b.current.Load()
		next := maps.Clone(*seen)
		if !change(next) {
			return false
		}
		if b.current.CompareAndSwap(seen, &next) {
			return true
		}
	}
}

func (b *paneBook) byToken(token RunToken) (*pane, bool) {
	found, present := (*b.current.Load())[token]
	return found, present
}

func (b *paneBook) byMission(missionID id.Mission) (*pane, bool) {
	for _, held := range *b.current.Load() {
		if held.mission == missionID {
			return held, true
		}
	}
	return nil, false
}

func (b *paneBook) all() []*pane {
	return slices.Collect(maps.Values(*b.current.Load()))
}
